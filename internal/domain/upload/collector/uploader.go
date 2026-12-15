package collector

import (
	"fmt"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
	"github.com/wangzhezhidao/robot-agent/pkg/utils"
)

type UploadItem struct {
	LoaclFile *FileItem
	TaskItem  httpclient.ListTasksItem `json:"taskItem"`
}

type UploadNowReq struct {
	FileId      string `json:"fileId" from:"fileId" `
	TaskId      uint   `json:"taskId" from:"taskId" `
	EquipInstId uint   `json:"equipInstId" from:"equipInstId" `
}

type Uploader struct {
	// 上传队列
	uploadQueue *UploadQueue
	uploadNum   *atomic.Int32
	upLoadMutex *sync.Mutex

	IsClosed bool `json:"isClosed"`
}

func (u *Uploader) FindUploadFiles(userCfg *UpCfg, flags httpclient.DataToolCfg, tasks []*TaskItem) (err error) {

	if !u.isUploadTime(flags) {
		logs.Infof("Not in upload time window, skipping upload %v", flags)
		return
	}
	// 先找出已经上传成功的文件，从上传队列里移除，并更新列表状态。

	// 再找出修改时间最远的前10待上传文件，加入上传队列，开始上传。
	allLocalFiles := make([]*UploadItem, 0, 256)

	for i := range tasks {

		for j := range tasks[i].LocalFiles {
			// 已经在上传队列里的，使用上传队列状态，更新缓存状态
			val, ok := u.uploadQueue.Get(tasks[i].LocalFiles[j].FileId)
			if ok {
				tasks[i].LocalFiles[j] = val.LoaclFile

				if val.LoaclFile.Status == FileStatusSuccess {
					u.uploadQueue.Remove(tasks[i].LocalFiles[j].FileId)
				}
			}

			if tasks[i].LocalFiles[j].Status == FileStatusCanUpload || tasks[i].LocalFiles[j].Status == FileStatusFailed {
				uploadItem := &UploadItem{
					LoaclFile: tasks[i].LocalFiles[j],
					TaskItem:  tasks[i].ListTasksItem,
				}
				allLocalFiles = append(allLocalFiles, uploadItem)
			}
		}
	}

	// 按照修改时间排序，优先上传修改时间最远的文件
	sort.Slice(allLocalFiles, func(i, j int) bool {
		if allLocalFiles[i].LoaclFile.Status == allLocalFiles[j].LoaclFile.Status {
			return allLocalFiles[i].LoaclFile.ModTime < allLocalFiles[j].LoaclFile.ModTime
		}
		return allLocalFiles[i].LoaclFile.Status == FileStatusCanUpload
	})

	for i := range allLocalFiles {
		isFull, err := u.SendFileToUpload(allLocalFiles[i], flags, userCfg)
		if err != nil {
			logs.Errorf("Uploader SendFileToUpload error: %v", err)
			continue
		}
		if isFull {
			logs.Warnf("Uploader Upload queue is full, user %s, upload limit %d, now %d", userCfg.LoginUser.DisplayName, flags.UploadLimit, u.uploadNum.Load())
			break
		}
		// 先标记为上传中，等真正上传时再更新状态
		allLocalFiles[i].LoaclFile.Status = FileStatusUploading
	}

	return
}

func (u *Uploader) SendFileToUpload(file *UploadItem, flags httpclient.DataToolCfg, globalCfg *UpCfg) (isFull bool, err error) {
	if flags.UploadLimit <= 0 {
		flags.UploadLimit = 10
	}
	if u.IsClosed {
		isFull = true
		return
	}

	// 这里还是得加锁，批量刷的上传，这里来不及+1。抢不到锁等下次
	if !u.upLoadMutex.TryLock() {
		isFull = true
		err = fmt.Errorf("Uploader failed to acquire upload lock, upload is busy")
		return
	}
	defer u.upLoadMutex.Unlock()

	if u.uploadNum.Load() >= int32(flags.UploadLimit) {
		isFull = true
		logs.Warnf("Uploader Upload limit reached (%d -- %d), skipping file: %s", u.uploadNum.Load(), flags.UploadLimit, file.LoaclFile.Path)
		return
	}

	u.uploadSync(file, globalCfg, false)
	return
}

func (u *Uploader) RemoveFileFromUpload(fileId string) {
	if u.uploadQueue != nil {
		u.uploadQueue.Remove(fileId)
	}
}

func (u *Uploader) UploadNum() int {
	if u == nil || u.uploadNum == nil {
		return -1
	}
	return int(u.uploadNum.Load())
}

func (u *Uploader) uploadSync(file *UploadItem, flags *UpCfg, repush bool) {
	if u.uploadQueue == nil {
		u.uploadQueue = NewUploadQueue()
	}

	// ⚠️⚠️⚠️ atomic.Int32 只能在单个协程内使用，如果有多个协程实例，无法共享这个计数器。
	u.uploadNum.Add(1)
	u.uploadQueue.Set(file.LoaclFile.FileId, file)

	go func() {
		defer u.uploadNum.Add(-1)

		defer func() {
			if r := recover(); r != nil {
				file.LoaclFile.Status = FileStatusFailed
				file.LoaclFile.FailedReason = "Panic occurred during upload ," + fmt.Sprint(r)
				logs.Errorf("Panic occurred while uploading file %s: %v", file.LoaclFile.Path, r)
			}
		}()

		// 这是一个耗时的操作
		err := DataPushV3(file, flags, repush, &u.IsClosed)
		if err != nil {
			file.LoaclFile.Progress = 0
			file.LoaclFile.Status = FileStatusFailed
			file.LoaclFile.FailedReason = err.Error()
			logs.Errorf("Uploader uploadSync Failed to upload file %s: %v", file.LoaclFile.Path, err)
			return
		}
		file.LoaclFile.Status = FileStatusSuccess
		file.LoaclFile.Progress = 100
		logs.Infof("Uploader uploadSync Finished uploading file %s", file.LoaclFile.Path)
	}()
}

func (u *Uploader) isUploadTime(flags httpclient.DataToolCfg) bool {
	return u.isUploadTimeAt(flags, time.Now())
}

func (u *Uploader) isUploadTimeAt(flags httpclient.DataToolCfg, now time.Time) bool {
	if flags.UploadStart == "" || flags.UploadEnd == "" {
		return true
	}

	startTime, _ := time.Parse("15:04", flags.UploadStart)
	endTime, _ := time.Parse("15:04", flags.UploadEnd)

	// 统一到同一基准日期，只比较时分
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := base.Add(time.Duration(startTime.Hour())*time.Hour + time.Duration(startTime.Minute())*time.Minute)
	end := base.Add(time.Duration(endTime.Hour())*time.Hour + time.Duration(endTime.Minute())*time.Minute)

	// 跨天处理，如 20:00 - 03:00
	if end.Before(start) {
		if !now.After(end) { // now <= end，属于次日凌晨的部分
			start = start.Add(-24 * time.Hour)
		} else {
			end = end.Add(24 * time.Hour)
		}
	}

	return !now.Before(start) && !now.After(end)
}

func DataPushV3(file *UploadItem, flags *UpCfg, repush bool, isClosed *bool) (err error) {
	if file.TaskItem.ID == 0 || file.LoaclFile.EquipInst.ID == 0 {
		return fmt.Errorf("taskId and equipInstID must be specified")
	}

	client := httpclient.NewClientUpFile(flags.ServerURL, flags.LoginUser.Token)
	_, err = os.Stat(file.LoaclFile.Path)
	if err != nil {
		return fmt.Errorf("file %s not exists", file.LoaclFile.Path)
	}
	doneFilePath := file.LoaclFile.Path + ".done"
	_, err = os.Stat(doneFilePath)
	if err == nil && !repush {
		fmt.Printf("data file %s has been pushed before, skipped\n", file.LoaclFile.Path)
		return nil
	}

	ch := make(chan utils.ProgressBar)
	defer close(ch)
	go func() {
		for progress := range ch {
			file.LoaclFile.Progress = int(float64(progress.Current) / float64(progress.Total) * 100)
			logs.Infof("task %d, uploading %s: %.2f%%\n", file.TaskItem.ID, file.LoaclFile.Name, float64(file.LoaclFile.Progress))
		}
	}()

	err = client.PushTaskFileV3(file.LoaclFile.Path, file.LoaclFile.EquipInst.ID, file.TaskItem.ID, isClosed, ch)
	if err != nil {
		logs.Errorf("failed to push data file %s: %v\n", file.LoaclFile.Path, err)
	} else {
		logs.Infof("successfully pushed data file %s\n", file.LoaclFile.Path)
		//创建.done文件
		doneFilePath := file.LoaclFile.Path + ".done"
		logs.Infof("create done file %s\n", doneFilePath)
		f, err := os.Create(doneFilePath)
		if err != nil {
			logs.Errorf("failed to create done file %s: %v\n", doneFilePath, err)
		} else {
			f.Close()
		}
	}
	return
}
