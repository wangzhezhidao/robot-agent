package upload

import (
	"context"

	"github.com/samber/lo"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/helper"
	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
)

func (a *uploadAggregate) Dashboard(ctx context.Context, ty string) (resp DashboardResp, err error) {
	if a.staticDashVar == nil {
		resp = DashboardResp{}
		return
	}
	if ty == "user" {
		resp = DashboardResp{
			UpUserNum: a.staticDashVar.UpUserNum,
		}

		for i := range a.staticDashVar.UserInfoList {
			temp := a.staticDashVar.UserInfoList[i]
			if temp.AK != "" {
				cltSvc := collector.GetCollectorSvc(temp.AK)
				temp.UploadNum = cltSvc.Uploader.UploadNum()
			}
			temp.TaskList = nil
			resp.UserInfoList = append(resp.UserInfoList, temp)
		}
		return
	}

	resp = *a.staticDashVar
	return
}

func (a *uploadAggregate) genUserInfo(loginUser *login.LoginUser, cltSvc *collector.CollectorSvc, userCfg *collector.UpCfg, groupCfg httpclient.DataToolCfg) (userInfo *UserInfo, err error) {
	taskArr, err := cltSvc.FindTasks(userCfg, groupCfg)
	if err != nil {
		return
	}

	userInfo = &UserInfo{
		AK:          loginUser.AK,
		UserName:    loginUser.DisplayName,
		TaskNum:     len(taskArr),
		UploadNum:   cltSvc.Uploader.UploadNum(),
		DataToolCfg: groupCfg,
		StatusMap:   map[string]int{},
	}

	var allSize int64 = 0

	for _, task := range taskArr {
		if task.CollectStatus == httpclient.TaskStatusCompleted {
			continue
		}

		taskInfo := TaskUpInfo{
			TaskId:          task.ID,
			TaskName:        task.Name,
			TaskLocalDir:    task.TaskLocalDir,
			TotalLocalFiles: len(task.LocalFiles),
			StatusMap:       map[string]int{},
		}

		totalSize := lo.SumBy(task.LocalFiles, func(file *collector.FileItem) int64 {
			return file.Size
		})
		allSize += totalSize
		taskInfo.TotalLocalSize = helper.FileSize(totalSize)

		tmpMap := lo.GroupBy(task.LocalFiles, func(file *collector.FileItem) string {
			statusDesp := ""
			switch file.Status {
			case collector.FileStatusFailed:
				statusDesp = "失败"
			case collector.FileStatusSuccess:
				statusDesp = "成功"
			case collector.FileStatusUploading:
				statusDesp = "上传中"
			case collector.FileStatusCanUpload:
				statusDesp = "可上传"
			case collector.FileStatusDuplicate:
				statusDesp = "已重复"
			case collector.FileStatusWriting:
				statusDesp = "写入中"
			default:
				statusDesp = "未知状态"
			}
			return statusDesp
		})

		for status, items := range tmpMap {
			taskInfo.StatusMap[status] = len(items)
			userInfo.StatusMap[status] += len(items)
		}

		userInfo.TaskList = append(userInfo.TaskList, taskInfo)
	}

	userInfo.AllFilesNum = lo.SumBy(userInfo.TaskList, func(taskInfo TaskUpInfo) int {
		return taskInfo.TotalLocalFiles
	})
	userInfo.AllSize = helper.FileSize(allSize)

	return
}
