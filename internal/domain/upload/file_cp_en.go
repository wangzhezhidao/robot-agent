package upload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/samber/lo"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
)

const (
	CfgfileRootPath = "./configs"

	// copyTmpSuffix 复制过程中的临时文件后缀，复制完成后改名为目标文件，
	// 避免扫描器/上传器读到半个文件。
	copyTmpSuffix = ".copying"
	// doneFileSuffix collector.Uploader 上传成功后写入的标记文件，不作为源文件复制。
	doneFileSuffix = ".done"

	// 正在写入中的文件判定：
	// 修改时间在 recentModifyWin 之内视为"可能仍在写入"，需要间隔 sampleInterval 再采样一次，
	// 大小与修改时间都没变化才认为写入已完成。
	recentModifyWin = time.Minute
	sampleInterval  = 2 * time.Second
)

// errFileWriting 源文件仍在写入中，本次跳过。
var errFileWriting = errors.New("file is still writing")

// logFileCopy 向 ch 发送一条文件复制进度日志。
// ch 为 nil 时静默忽略，使调用方可以按需订阅而不必自己建丢弃 channel。
func logFileCopy(ch chan<- string, msg string) {
	if ch == nil {
		return
	}
	ch <- msg
}

type taskFileCopyEn struct {
	TaskId int
	UserAk string
}

func newTaskFileCopyEn(taskId int, ak string) *taskFileCopyEn {
	return &taskFileCopyEn{
		TaskId: taskId,
		UserAk: ak,
	}
}

func (e *taskFileCopyEn) SetFileCopyCfgs(fileCopyCfgs []TaskFileCopyCfg) error {
	if fileCopyCfgs == nil {
		fileCopyCfgs = make([]TaskFileCopyCfg, 0)
	}

	data, err := json.MarshalIndent(fileCopyCfgs, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal fileCopyCfgs failed: %w", err)
	}

	// 配置文件路径: CfgfileRootPath/{ak}/{taskId}.json
	akDir := filepath.Join(CfgfileRootPath, e.UserAk)
	if err = os.MkdirAll(akDir, os.ModePerm); err != nil {
		return fmt.Errorf("create cfg dir %s failed: %w", akDir, err)
	}

	cfgFilePath := filepath.Join(akDir, fmt.Sprintf("%d.json", e.TaskId))
	if err = os.WriteFile(cfgFilePath, data, 0644); err != nil {
		return fmt.Errorf("write cfg file %s failed: %w", cfgFilePath, err)
	}

	return nil
}

func (e *taskFileCopyEn) GetFileCopyCfgs() (fileCopyCfgs []TaskFileCopyCfg, err error) {
	cfgFilePath := filepath.Join(CfgfileRootPath, e.UserAk, fmt.Sprintf("%d.json", e.TaskId))

	data, err := os.ReadFile(cfgFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read cfg file %s failed: %w", cfgFilePath, err)
	}

	if len(data) == 0 {
		return nil, nil
	}

	if err = json.Unmarshal(data, &fileCopyCfgs); err != nil {
		return nil, fmt.Errorf("unmarshal cfg file %s failed: %w", cfgFilePath, err)
	}

	return fileCopyCfgs, nil
}

// CopyFiles 按 fileCopyCfgs 的配置，从每个设备实例的源目录中找出匹配 FileRegex 的文件，
// 复制到 task 对应的本地目录（与 collector.scanLocalFiles 扫描的目录结构一致）：
//
//	{task.TaskLocalDir}/设备实例{ID}_{Name}/{文件名}
//
// 规则：
//   - 只扫描源目录下的第一层文件，子目录直接跳过（不递归）；
//   - 源文件仍在写入中（大小/修改时间不稳定）时不复制；
//   - 目标目录已存在同名文件时不复制；
//   - 复制先写 .copying 临时文件，成功后改名，避免上传器读到不完整的文件；
//   - IsDelSourceFile 为 true 时，复制成功后删除源文件。
func (e *taskFileCopyEn) CopyFiles(task *collector.TaskItem, equipIns []*httpclient.ListEquipInstsItem, ch chan<- string) (err error) {
	fileCopyCfgs, err := e.GetFileCopyCfgs()
	if err != nil {
		return
	}
	if len(fileCopyCfgs) == 0 || task == nil {
		return
	}
	logFileCopy(ch, "FileCopy Cron start copy files for task "+fmt.Sprintf("%d", task.ID)+" with "+fmt.Sprintf("%d", len(fileCopyCfgs))+" fileCopy configs")

	cfgByInst := lo.SliceToMap(fileCopyCfgs, func(item TaskFileCopyCfg) (uint, TaskFileCopyCfg) {
		return item.ID, item
	})

	for i := range equipIns {
		inst := equipIns[i]
		cfg, has := cfgByInst[inst.ID]
		if !has {
			continue
		}
		if strings.TrimSpace(cfg.FileSourcePath) == "" {
			continue
		}
		if subErr := e.copyInstFiles(task, inst, cfg, ch); subErr != nil {
			err = errors.Join(err, subErr)
			logFileCopy(ch, "FileCopy Cron copy files for task "+fmt.Sprintf("%d", task.ID)+" equipIns "+fmt.Sprintf("%d", inst.ID)+" "+inst.Name+" failed: "+subErr.Error())
		}
	}

	return
}

func (e *taskFileCopyEn) copyInstFiles(task *collector.TaskItem, inst *httpclient.ListEquipInstsItem, cfg TaskFileCopyCfg, ch chan<- string) (err error) {
	srcDir := filepath.Clean(cfg.FileSourcePath)
	srcInfo, statErr := os.Stat(srcDir)
	if statErr != nil {
		return fmt.Errorf("任务%d 设备实例%d 源路径 %s 不可用: %w", task.ID, inst.ID, srcDir, statErr)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("任务%d 设备实例%d 源路径 %s 不是目录", task.ID, inst.ID, srcDir)
	}

	fileRegex, reErr := compileFileRegex(cfg.FileRegex)
	if reErr != nil {
		return fmt.Errorf("任务%d 设备实例%d %w", task.ID, inst.ID, reErr)
	}
	if fileRegex == nil {
		logFileCopy(ch, fmt.Sprintf("任务%d 设备实例%d 正则表达式 %s 无效", task.ID, inst.ID, cfg.FileRegex))
		return nil
	}

	dstDir := filepath.Join(task.TaskLocalDir, fmt.Sprintf("设备实例%d_%s", inst.ID, inst.Name))
	if mkErr := os.MkdirAll(dstDir, os.ModePerm); mkErr != nil {
		return fmt.Errorf("创建目标目录 %s failed: %w", dstDir, mkErr)
	}

	var copied, skipped, failed int
	// 只读取源目录第一层，子目录直接跳过
	entries, readErr := os.ReadDir(srcDir)
	if readErr != nil {
		return fmt.Errorf("扫描源目录 %s failed: %w", srcDir, readErr)
	}

	logFileCopy(ch, "FileCopy Cron copy files for task "+fmt.Sprintf("%d", task.ID)+"ReadDir find "+fmt.Sprintf("%d", len(entries))+" DirEntry")

	for i := range entries {
		d := entries[i]
		if d.IsDir() {
			continue
		}
		if !d.Type().IsRegular() {
			continue
		}

		name := d.Name()
		logFileCopy(ch, "FileCopy Cron copy files for task "+fmt.Sprintf("%d", task.ID)+" deal file "+name)
		// 上传标记文件、复制中的临时文件、隐藏文件都不是源文件
		if strings.HasSuffix(name, doneFileSuffix) || strings.HasSuffix(name, copyTmpSuffix) || isHidden(name) {
			continue
		}
		if !fileRegex.MatchString(name) {
			continue
		}

		srcPath := filepath.Join(srcDir, name)
		dstPath := filepath.Join(dstDir, name)
		if _, statErr := os.Stat(dstPath); statErr == nil {
			// 已存在同名文件，不覆盖
			skipped++
			continue
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			logs.Errorf("FileCopy 任务%d 检查目标文件 %s 失败: %v", task.ID, dstPath, statErr)
			skipped++
			continue
		}

		logFileCopy(ch, "FileCopy Cron copy files for task "+fmt.Sprintf("%d", task.ID)+" copy "+srcPath+" ----> "+dstPath)
		_, cpErr := e.copyOne(srcPath, dstPath, cfg.IsDelSourceFile)
		if cpErr != nil {
			if errors.Is(cpErr, errFileWriting) {
				logs.Infof("FileCopy 任务%d 文件 %s 写入中，跳过", task.ID, srcPath)
				skipped++
			} else {
				logs.Errorf("FileCopy 任务%d 复制 %s 失败: %v", task.ID, srcPath, cpErr)
				failed++
				logFileCopy(ch, "FileCopy Cron copy files for task "+fmt.Sprintf("%d", task.ID)+" copy file "+name+" failed: "+cpErr.Error())
			}
			continue
		}
		copied++
		logFileCopy(ch, "FileCopy Cron copy files for task "+fmt.Sprintf("%d", task.ID)+" copy file "+name+" success")
	}

	if copied+skipped+failed > 0 {
		logs.Infof("FileCopy 任务%d 设备实例%d(%s) %s -> %s: 复制 %d, 跳过 %d, 失败 %d",
			task.ID, inst.ID, inst.Name, srcDir, dstDir, copied, skipped, failed)
		// 汇总行推给前端，逐文件的跳过原因太啰嗦不适合直接展示
		logFileCopy(ch, fmt.Sprintf("FileCopy Cron task %d equipIns %d(%s) 汇总: 复制 %d, 跳过 %d, 失败 %d",
			task.ID, inst.ID, inst.Name, copied, skipped, failed))
	}
	return
}

// copyOne 复制单个文件：先确认源文件写入已完成，复制后再复核，
// 期间源文件有变化（仍在写入）则丢弃副本并返回 errFileWriting。
func (e *taskFileCopyEn) copyOne(srcPath, dstPath string, delSource bool) (copied bool, err error) {
	before, ok, err := statStableFile(srcPath)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, errFileWriting
	}

	tmpPath := dstPath + copyTmpSuffix
	_ = os.Remove(tmpPath)

	src, err := os.Open(srcPath)
	if err != nil {
		return false, fmt.Errorf("open %s failed: %w", srcPath, err)
	}

	dst, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, before.Mode().Perm())
	if err != nil {
		src.Close()
		return false, fmt.Errorf("create %s failed: %w", tmpPath, err)
	}

	copiedBytes, cpErr := io.Copy(dst, src)
	syncErr := dst.Sync()
	dstCloseErr := dst.Close()
	// 必须在删除源文件前关闭句柄，否则 Windows 上源文件被占用无法删除
	srcCloseErr := src.Close()

	cleanup := func() {
		_ = os.Remove(tmpPath)
	}
	if cpErr != nil || syncErr != nil || dstCloseErr != nil || srcCloseErr != nil {
		cleanup()
		return false, fmt.Errorf("write %s failed: copy=%v sync=%v closeDst=%v closeSrc=%v",
			tmpPath, cpErr, syncErr, dstCloseErr, srcCloseErr)
	}
	if copiedBytes != before.Size() {
		cleanup()
		return false, errFileWriting
	}

	// 复制期间源文件若又被追加写入，大小或修改时间会变化，此时副本不可信
	after, err := os.Stat(srcPath)
	if err != nil {
		cleanup()
		return false, fmt.Errorf("stat %s failed: %w", srcPath, err)
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		cleanup()
		return false, errFileWriting
	}

	if err = os.Rename(tmpPath, dstPath); err != nil {
		cleanup()
		return false, fmt.Errorf("rename %s -> %s failed: %w", tmpPath, dstPath, err)
	}

	if delSource {
		if err = os.Remove(srcPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			logs.Errorf("FileCopy 删除源文件 %s 失败: %v", srcPath, err)
		}
	}
	return true, nil
}

// statStableFile 判断文件是否已停止写入：
// 修改时间在 recentModifyWin 内的文件，间隔 sampleInterval 二次采样，
// 大小与修改时间均未变化才认为写入完成。
func statStableFile(path string) (info os.FileInfo, stable bool, err error) {
	info, err = os.Stat(path)
	if err != nil {
		return nil, false, fmt.Errorf("stat %s failed: %w", path, err)
	}
	if !info.ModTime().Before(time.Now().Add(-recentModifyWin)) {
		time.Sleep(sampleInterval)
		newInfo, err := os.Stat(path)
		if err != nil {
			return nil, false, fmt.Errorf("stat %s failed: %w", path, err)
		}
		if newInfo.Size() != info.Size() || !newInfo.ModTime().Equal(info.ModTime()) {
			return nil, false, nil
		}
		info = newInfo
	}
	return info, true, nil
}

// compileFileRegex 编译文件匹配正则；空正则返回 nil 表示匹配全部文件。
func compileFileRegex(expr string) (*regexp.Regexp, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, nil
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("文件正则 %q 无效: %w", expr, err)
	}
	return re, nil
}

func isHidden(name string) bool {
	return len(name) > 1 && strings.HasPrefix(name, ".")
}
