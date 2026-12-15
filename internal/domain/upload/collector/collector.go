package collector

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/samber/lo"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
	"golang.org/x/sync/errgroup"
)

const CacheKeyListInst1 = "CacheKeyListInst"

const (
	QueryTypeAll        = "all"
	QueryTypeCompleted  = "completed"  // 已达标,以满足上传数量。
	QueryTypeUploadable = "uploadable" // 可上传
	QueryTypeUnmet      = "unmet"      // 未达标
	QueryTypeUploading  = "uploading"  // 上传中
)

type CollectorSvc struct {
	Uploader      *Uploader
	ak            string
	cache         *TaskItemCacher
	cacheFileSize *ttlcache.Cache[string, int64]
	cacheListInst *ttlcache.Cache[string, []*httpclient.ListEquipInstsItem]
	syncListMu    sync.Mutex
}

func NewCollectorSvc(ak string) *CollectorSvc {
	return &CollectorSvc{
		ak:            ak,
		syncListMu:    sync.Mutex{},
		cache:         &TaskItemCacher{},
		cacheFileSize: ttlcache.New[string, int64](),
		cacheListInst: ttlcache.New[string, []*httpclient.ListEquipInstsItem](),
		Uploader: &Uploader{
			uploadQueue: NewUploadQueue(),
			uploadNum:   &atomic.Int32{},
			upLoadMutex: &sync.Mutex{},
		},
	}
}

func (svc *CollectorSvc) Close() {
	svc.Uploader.IsClosed = true
}

// 刷新任务列表，并且 创建数据文件夹 更新缓存
func (svc *CollectorSvc) SyncList(userCfg *UpCfg, flags httpclient.DataToolCfg) (err error) {
	// 加锁，上次续任务未完成前，不允许再次执行，避免重复创建文件夹和重复上传
	if !svc.syncListMu.TryLock() {
		logs.Infof("SyncList already in progress, skipping.")
		return
	}
	defer svc.syncListMu.Unlock()

	svc.cache.Lock()
	defer svc.cache.Unlock()

	logs.Infof("Sync Task List And Scan Files... UserName: %s", userCfg.LoginUser.DisplayName)

	defer func() {
		if r := recover(); r != nil {
			logs.Errorf("SyncList Sync Task List And Scan Files... panic: %v", r)
		}
	}()

	client := httpclient.NewClient(userCfg.ServerURL, userCfg.LoginUser.Token)

	reqEquipInst := httpclient.EquipInsReq{CmnReq: httpclient.CmnReq{
		Page: 1,
		Size: 999,
	}, UserID: userCfg.LoginUser.UserID}

	instAtt, _, err := client.ListEquipInsts(reqEquipInst)
	if err != nil || len(instAtt) == 0 {
		logs.Errorf("SyncList Sync Task List And Scan Files... 当前用户 %s 无设备实例，请先绑定设备！", userCfg.LoginUser.DisplayName)
		return
	}
	svc.cacheListInst.Set(CacheKeyListInst1+svc.ak, instAtt, ttlcache.NoTTL)

	for _, inst := range instAtt {
		logs.Infof("SyncList Sync Task List And Scan Files... 当前用户 %s 设备实例 %s 已绑定！", userCfg.LoginUser.DisplayName, inst.Name)
	}

	req := httpclient.TaskListReq{
		CmnReq: httpclient.CmnReq{
			Page: 1,
			Size: 999,
		},
		CollectorID: userCfg.LoginUser.UserID,
	}

	objs, _, err := client.ListTasks(req)
	if err != nil {
		logs.Errorf("SyncList Sync Task List And Scan Files... 当前用户 %s 采集任务列表失败！", userCfg.LoginUser.DisplayName)
		return
	}

	if len(objs) == 0 && userCfg.LoginUser.IsAdmin {
		// 管理员账号，且没有任务，尝试获取所有任务
		req.CollectorID = 0
		req.CollectorGroupID = 0
		req.Page = 1
		req.Size = 22
		objs, _, err = client.ListTasks(req)
		if err != nil {
			logs.Errorf("获取超管采集任务列表失败！")
			return
		}
	}

	taskArr := make([]*TaskItem, 0, len(objs))
	dataPath := userCfg.DataRootPath
	if dataPath == "" {
		execPath, err2 := os.Executable()
		if err2 == nil {
			dataPath = filepath.Dir(execPath)
		} else {
			dataPath = "."
		}
	}

	wg := errgroup.Group{}

	clientTmp := httpclient.NewClient(userCfg.ServerURL, userCfg.LoginUser.Token)
	for i := range objs {
		if objs[i].CollectStatus == httpclient.TaskStatusCompleted {
			continue
		}
		wg.Go(func() error {
			taskItem, err := svc.parsTaskItem(instAtt, objs[i], dataPath, clientTmp)
			if err != nil {
				return err
			}
			taskArr = append(taskArr, taskItem)
			return nil
		})
	}

	err = wg.Wait()
	if err != nil {
		logs.Errorf("Sync Task List error: %v", err)
		return
	}

	// 需要选中上传中的文件,故意乱序
	err = svc.Uploader.FindUploadFiles(userCfg, flags, taskArr)
	if err != nil {
		logs.Errorf("FindUploadFiles error: %v", err)
		return
	}

	sort.Slice(taskArr, func(i, j int) bool {
		return taskArr[i].ID > taskArr[j].ID
	})

	svc.cache.SetTasks(taskArr)
	return
}

// 用户点击刷新，只对本地文件进行扫描
func (svc *CollectorSvc) FindTasks(userCfg *UpCfg, flags httpclient.DataToolCfg) (tasks []*TaskItem, err error) {
	taskArr := svc.cache.GetTasks()
	if len(taskArr) == 0 {
		err = svc.SyncList(userCfg, flags)
		if err != nil {
			logs.Errorf("SyncList error: %v", err)
			return
		}
		taskArr = svc.cache.GetTasks()
		return
	}

	// 遍历任务列表，并扫描本地文件的变化

	instArr := svc.cacheListInst.Get(CacheKeyListInst1 + svc.ak)
	if instArr == nil {
		logs.Errorf("当前用户无设备实例，请先绑定设备！")
		err = fmt.Errorf("no equipment instance found for current user")
		return
	}

	// 遍历任务列表，并扫描本地文件的变化
	for i, task := range taskArr {
		tmpTask := taskArr[i]

		switch userCfg.QueryType {
		case QueryTypeCompleted:
			if float64(task.TaskFileCount) >= float64(task.Quantity)*task.RedundantFactor {
				tmpTask.LocalFiles = nil
				tasks = append(tasks, tmpTask)
			}
		case QueryTypeUnmet:
			if float64(task.TaskFileCount) < float64(task.Quantity)*task.RedundantFactor {
				tmpTask.LocalFiles = nil
				tasks = append(tasks, tmpTask)
			}
		case QueryTypeUploadable:
			localFiles, err := svc.ScanLocalFiles(userCfg, task, instArr.Value())
			if err != nil {
				logs.Errorf("扫描任务%d本地文件失败: %v", task.ID, err)
				continue
			}
			queryFiles := lo.Filter(localFiles, func(it *FileItem, _ int) bool {
				return it.Status == FileStatusUploading || it.Status == FileStatusWriting || it.Status == FileStatusCanUpload ||
					it.Status == FileStatusFailed
			})
			if len(queryFiles) == 0 {
				continue
			}
			tmpTask.LocalFiles = queryFiles
			tasks = append(tasks, tmpTask)
		case QueryTypeUploading:
			localFiles, err := svc.ScanLocalFiles(userCfg, task, instArr.Value())
			if err != nil {
				logs.Errorf("扫描任务%d本地文件失败: %v", task.ID, err)
				continue
			}
			queryFiles := lo.Filter(localFiles, func(it *FileItem, _ int) bool {
				return it.Status == FileStatusUploading
			})
			if len(queryFiles) == 0 {
				continue
			}
			tmpTask.LocalFiles = queryFiles
			tasks = append(tasks, tmpTask)
		case QueryTypeAll:
			fallthrough
		default:
			localFiles, err := svc.ScanLocalFiles(userCfg, task, instArr.Value())
			if err != nil {
				logs.Errorf("扫描任务%d本地文件失败: %v", task.ID, err)
				continue
			}
			tmpTask.LocalFiles = localFiles
			tasks = append(tasks, tmpTask)
		}
	}

	return
}

func (svc *CollectorSvc) ScanLocalFiles(userCfg *UpCfg, task *TaskItem, instArr []*httpclient.ListEquipInstsItem) (localFiles []*FileItem, err error) {
	prvFiles := lo.SliceToMap(task.LocalFiles, func(it *FileItem) (string, *FileItem) { return it.FileId, it })
	localFiles, err = svc.scanLocalFiles(task, instArr, prvFiles, task.HttpFiles)
	if err != nil {
		logs.Errorf("扫描任务%d本地文件失败: %v", task.ID, err)
	}
	if !userCfg.NeedDuplicate {
		localFiles = lo.Filter(localFiles, func(it *FileItem, _ int) bool {
			return it.Status != FileStatusDuplicate
		})
	}
	return
}

func (svc *CollectorSvc) UploadFileNow(req UploadNowReq, flags *UpCfg) (err error) {
	if req.EquipInstId == 0 || req.TaskId == 0 || req.FileId == "" {
		return fmt.Errorf("invalid parameters")
	}

	svc.cache.Lock()
	defer svc.cache.Unlock()
	// 插队上传，不考虑上传队列长度和上传时间窗口等限制，直接上传

	taskArr := svc.cache.GetTasks()

	reqTasks := lo.Filter(taskArr, func(it *TaskItem, _ int) bool { return it.ID == req.TaskId })
	if len(reqTasks) == 0 {
		return fmt.Errorf("task not found: %d", req.TaskId)
	}

	for j := range reqTasks[0].LocalFiles {
		if reqTasks[0].LocalFiles[j].FileId == req.FileId &&
			reqTasks[0].LocalFiles[j].EquipInst.ID == req.EquipInstId {
			// 上传中，或 写入中  禁止上传
			if reqTasks[0].LocalFiles[j].Status == FileStatusUploading || reqTasks[0].LocalFiles[j].Status == FileStatusWriting {
				return fmt.Errorf("file  is currently uploading or writing, please try again later")
			}

			svc.Uploader.uploadSync(&UploadItem{
				LoaclFile: reqTasks[0].LocalFiles[j],
				TaskItem:  reqTasks[0].ListTasksItem,
			}, flags, true)
			reqTasks[0].LocalFiles[j].Status = FileStatusUploading
		}
	}

	svc.cache.SetTasks(taskArr)

	return
}

func (svc *CollectorSvc) FindInsts() (objs []*httpclient.ListEquipInstsItem, err error) {
	instArr := svc.cacheListInst.Get(CacheKeyListInst1 + svc.ak)
	if instArr == nil {
		err = fmt.Errorf("no equipment instance found for current user")
		return
	}
	objs = instArr.Value()
	return
}

func (svc *CollectorSvc) parsTaskItem(instAtt []*httpclient.ListEquipInstsItem, obj *httpclient.ListTasksItem, dataPath string, client *httpclient.Client) (taskItem *TaskItem, err error) {
	localDir := fmt.Sprintf("%s/datas/任务%d_%s", dataPath, obj.ID, obj.Name)
	if _, err = os.Stat(localDir); os.IsNotExist(err) {
		err = os.MkdirAll(localDir, os.ModePerm)
		if err != nil {
			return
		}
	}
	logDir := fmt.Sprintf("%s/datas/任务%d_%s/log", dataPath, obj.ID, obj.Name)
	if _, err = os.Stat(logDir); os.IsNotExist(err) {
		os.MkdirAll(logDir, os.ModePerm)
	}

	taskItem = &TaskItem{
		ListTasksItem: *obj,
		TaskLocalDir:  localDir,
	}

	// 获取任务在服务端一存在的同名文件
	taskFiles, _, errFiles := client.ListTaskFiles(httpclient.TaskFilesReq{
		CmnReq: httpclient.CmnReq{
			Page: 1,
			Size: 9999,
		},
		TaskID: obj.ID,
	})
	if errFiles != nil {
		logs.Errorf("获取任务%d已存在的文件列表失败: %v", obj.ID, errFiles)
		return
	}

	httpFiles := taskHttpFile2Map(taskFiles)
	logs.Infof("任务%d（%s） 服务端文件 %d 个文件", obj.ID, obj.Name, len(httpFiles))

	taskItem.LocalFiles, err = svc.scanLocalFiles(taskItem, instAtt, nil, httpFiles)
	if err != nil {
		logs.Errorf("扫描任务%d本地文件失败: %v", obj.ID, err)
		return
	}

	taskItem.HttpFiles = httpFiles

	return
}

func (svc *CollectorSvc) scanLocalFiles(taskItem *TaskItem, instAtt []*httpclient.ListEquipInstsItem, prvFiles map[string]*FileItem,
	httpFiles map[string]*httpclient.TaskFileItem) (localFiles []*FileItem, err error) {
	if httpFiles == nil {
		httpFiles = make(map[string]*httpclient.TaskFileItem)
	}
	if prvFiles == nil {
		prvFiles = make(map[string]*FileItem)
	}

	for _, inst := range instAtt {
		logs.Infof("SyncList Scan Files... 任务%d-设备实例%d", taskItem.ListTasksItem.ID, inst.ID)

		instDir := path.Join(taskItem.TaskLocalDir, fmt.Sprintf("设备实例%d_%s", inst.ID, inst.Name))
		if _, err = os.Stat(instDir); os.IsNotExist(err) {
			err = os.MkdirAll(instDir, os.ModePerm)
			if err != nil {
				return
			}
		}
		equipInst := EquipInstItem{
			ID:   inst.ID,
			Name: inst.Name,
		}

		// 读取本地文件列表
		files, errIn := os.ReadDir(instDir)
		if errIn != nil {
			err = errIn
			return
		}

		// logs.Infof("SyncList Scan Files... 设备实例 %d 本地文件夹%s ,文件数量 %d", inst.ID, instDir, len(files))

		for _, file := range files {
			if !file.IsDir() {
				fileInfo, err := file.Info()
				if err != nil {
					continue
				}
				// 文件非 .hdf5 .zip 等压缩包格式的，跳过不处理
				ext := filepath.Ext(file.Name())
				switch ext {
				case ".hdf5", ".zip", ".gz", ".tar", ".7z", ".rar", ".mcap", ".rosbag":
				default:
					continue
				}

				var fileItem *FileItem
				if frvFile, ok := prvFiles[genFileId(taskItem.ID, inst.ID, file.Name())]; ok {
					// 已经在缓存里的，使用缓存状态，
					fileItem = frvFile
				} else {
					fileItem = &FileItem{
						FileId:    genFileId(taskItem.ListTasksItem.ID, inst.ID, file.Name()),
						EquipInst: equipInst,
						Name:      file.Name(),
						Path:      filepath.Join(instDir, file.Name()),
						Size:      fileInfo.Size(),
						SizeDesc:  formatSize(fileInfo.Size()),
						ModTime:   fileInfo.ModTime().Unix(),
						Status:    FileStatusWriting,
					}
				}

				// 判断文件是否已存在于服务端
				if _, exists := httpFiles[fileItem.FileId]; exists {
					fileItem.Status = FileStatusDuplicate
					fileItem.Progress = 100
				} else if fileItem.Status == FileStatusWriting {
					// 判断文件是否正在写入，如果文件大小在一定时间内没有变化，则认为文件写入完成，可以上传
					cacheKey := genLoaclCacheKey(taskItem.ListTasksItem.ID, inst.ID, file.Name())
					if prev := svc.cacheFileSize.Get(cacheKey); prev != nil && prev.Value() == fileInfo.Size() {
						fileItem.Status = FileStatusCanUpload
					}
					svc.cacheFileSize.Set(cacheKey, fileInfo.Size(), time.Minute*30)
				}

				localFiles = append(localFiles, fileItem)
			}
		}

		logs.Infof("SyncList Scan Files... 设备实例 %d 本地文件夹%s ,文件数量 %d", inst.ID, instDir, len(localFiles))
	}
	return
}

func genLoaclCacheKey(taskID uint, equipInstID uint, fileName string) string {
	return fmt.Sprintf("%d_%d_%s", taskID, equipInstID, fileName)
}

func formatSize(size int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
		TB = 1024 * GB
	)
	switch {
	case size >= TB:
		return fmt.Sprintf("%.2f TB", float64(size)/TB)
	case size >= GB:
		return fmt.Sprintf("%.2f GB", float64(size)/GB)
	case size >= MB:
		return fmt.Sprintf("%.2f MB", float64(size)/MB)
	case size >= KB:
		return fmt.Sprintf("%.2f KB", float64(size)/KB)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func taskHttpFile2Map(files []*httpclient.TaskFileItem) map[string]*httpclient.TaskFileItem {
	fileMap := make(map[string]*httpclient.TaskFileItem)
	for _, file := range files {
		fileId := genFileId(file.TaskID, file.EquipmentInstanceID, file.Filename)
		fileMap[fileId] = file
	}
	return fileMap
}
func genFileId(taskID uint, equipInstID uint, fileName string) string {
	return fmt.Sprintf("T%d_E%d_%s", taskID, equipInstID, fileName)
}

type TaskItem struct {
	httpclient.ListTasksItem
	TaskLocalDir string `json:"taskLocalDir"`
	// 任务文件整体 进度百分比，0-100
	Progress   int         `json:"progress"`
	LocalFiles []*FileItem `json:"localFiles"`
	// 服务端文件列表
	HttpFiles map[string]*httpclient.TaskFileItem `json:"httpFiles"`
}

type EquipInstItem struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type FileStatus string

const (
	// 文件状态：失败、上传中、成功、重复、写入中、可上传
	FileStatusFailed    = "failed"
	FileStatusUploading = "uploading"
	FileStatusSuccess   = "success"
	FileStatusDuplicate = "duplicate"
	FileStatusWriting   = "writing"
	FileStatusCanUpload = "canUpload"
)

type FileItem struct {
	FileId    string        `json:"fileId"`
	EquipInst EquipInstItem `json:"equipInst"`
	Name      string        `json:"name"`
	Path      string        `json:"path"`
	Size      int64         `json:"size"`
	SizeDesc  string        `json:"sizeDesc"`
	// 进度百分比，0-100
	Progress int `json:"progress"`
	// 上传状态，成功、失败、进行中
	Status FileStatus `json:"status"`
	// 失败原因
	FailedReason string `json:"failedReason"`
	ModTime      int64  `json:"fileCreateTime"`
}

type TaskItemCacher struct {
	RwMutex sync.RWMutex
	Tasks   []*TaskItem
}

func (c *TaskItemCacher) GetTasks() []*TaskItem {
	return c.Tasks
}

func (c *TaskItemCacher) SetTasks(tasks []*TaskItem) {
	c.Tasks = tasks
}

func (c *TaskItemCacher) Lock() {
	c.RwMutex.Lock()
}

func (c *TaskItemCacher) Unlock() {
	c.RwMutex.Unlock()
}
