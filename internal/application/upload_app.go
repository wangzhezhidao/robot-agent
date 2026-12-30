package application

import (
	"context"

	"github.com/wangzhezhidao/robot-agent/internal/domain/upload"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
)

func LoginDefaultUploader(flags DefaultUpFlagsVM) (err error) {
	logs.Infof("LoginDefaultUploader")
	// 启动默认上传器
	err = upload.SingleUploadAgg.LoginDefaultUploader(flags.DefaultUpFlags)
	if err != nil {
		logs.Errorf("LoginDefaultUploader failed: %v", err)
		return err
	}
	logs.Infof("LoginDefaultUploader success")
	return
}

func StartSyncAllCollector(ctx context.Context) (err error) {
	logs.Infof("StartSyncAllCollector")
	return upload.SingleUploadAgg.StartSyncAllCollector(ctx)
}

func FindDefaultUploaderTasks(req FindUserTasksVM) (tasks []*collector.TaskItem, err error) {
	return upload.SingleUploadAgg.FindDefaultUploaderTasks(req.UserQuery)
}

func FindUserTasks(req FindUserTasksVM) (tasks []*collector.TaskItem, err error) {
	tasks, err = upload.SingleUploadAgg.FindUserTasks(req.UserQuery)
	if err != nil {
		return
	}
	return
}

func UploadFileNow(req collector.UploadNowReq) (err error) {
	return upload.SingleUploadAgg.UploadFileNow(req)
}

func UploadUserFileNow(req collector.UploadNowReq, ak string) (err error) {
	return upload.SingleUploadAgg.UploadUserFileNow(req, ak)
}

func GetUserDefaultIni() (ini login.UserIni, err error) {
	return upload.SingleUploadAgg.GetUserDefaultIni()
}

func SaveUserIni(newCfg login.UserIni) (err error) {
	return upload.SingleUploadAgg.SaveUserIni(newCfg)
}

func Login(loginReq login.LoginReq) (resp login.LoginResp, err error) {
	return upload.SingleUploadAgg.Login(loginReq)
}

func CheckAK(ak string) (loginUser *login.LoginUser, err error) {
	return upload.SingleUploadAgg.CheckAK(ak)
}

func Dashboard(ctx context.Context, ty string) (resp upload.DashboardResp, err error) {
	return upload.SingleUploadAgg.Dashboard(ctx, ty)
}

func GetFileCopyCfgs(ak string, taskId int) (instAtt []TaskFileCopyCfgVM, err error) {
	objs, err := upload.SingleUploadAgg.GetFileCopyCfgs(ak, taskId)
	if err != nil {
		return
	}
	for i := range objs {
		instAtt = append(instAtt, TaskFileCopyCfgVM{
			TaskFileCopyCfg: objs[i],
		})
	}
	return
}

// fileCopyLogAppBuffer 应用层转发 channel 的深度，与领域层订阅缓冲保持一致策略。
const fileCopyLogAppBuffer = 200

// SubscribeFileCopyLogs 订阅领域层产生的文件复制进度日志，转成 WS 下行事件。
// 返回的 cancel 必须调用（或取消 ctx），用于退订并释放订阅缓冲。
func SubscribeFileCopyLogs(ctx context.Context) (eventCh <-chan FileCopyLogVM, cancel func()) {
	logCh, unsubscribe := upload.SingleUploadAgg.SubscribeFileCopyLogs(ctx)

	out := make(chan FileCopyLogVM, fileCopyLogAppBuffer)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-logCh:
				if !ok {
					return
				}
				select {
				case out <- NewFileCopyLogVM(msg):
				case <-ctx.Done():
					return
				default:
					// 下游消费不过来时丢弃，保证复制流程不被阻塞
				}
			}
		}
	}()

	return out, unsubscribe
}

func SetFileCopyCfgs(ctx context.Context, taskId int, fileCopyCfgs []TaskFileCopyCfgVM) (err error) {
	logs.InfoCtx(ctx, "SetFileCopyCfgs, taskId: %d, fileCopyCfgs: %v", taskId, fileCopyCfgs)
	cfgs := make([]upload.TaskFileCopyCfg, 0, len(fileCopyCfgs))
	for i := range fileCopyCfgs {
		cfgs = append(cfgs, fileCopyCfgs[i].TaskFileCopyCfg)
	}
	err = upload.SingleUploadAgg.SetFileCopyCfgs(ctx, taskId, cfgs)
	if err != nil {
		return err
	}

	return
}
