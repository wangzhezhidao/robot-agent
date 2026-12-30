package upload

import (
	"context"
	"fmt"
	"path"
	"time"

	eh "github.com/looplab/eventhorizon"
	"github.com/looplab/eventhorizon/aggregatestore/events"
	"github.com/samber/lo"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
)

func init() {
	sthAgg := &uploadAggregate{
		AggregateBase: events.NewAggregateBase(AgentAggregateType, aggregateRootID),
		cpFileLogs:    make(chan string, 100),
		fileCopyLogs:  newFileCopyLogHub(),
	}

	// 订阅跨域事件：Bot 启动时确保文件根目录存在
	// bus.RegisterEventHandler(eh.MatchEvents{chatGPT.BotStartedEvent}, sthAgg)

	SingleUploadAgg = sthAgg
}

// 想更多的表达"继承"建议使用匿名成员。具名成员表示组合。
type uploadAggregate struct {
	*events.AggregateBase //DDD框架约束
	staticDashVar         *DashboardResp
	cpFileLogs            chan string
	fileCopyLogs          *fileCopyLogHub
	ticker                *time.Ticker
	fileCopyTicker        *time.Ticker
	defaultUpCfg          *collector.UpCfg // 登录后用户参数
	defaultFlags          login.UserIni    // 配置文件控制参数
	defaultUpFlags        DefaultUpFlags   // 启动时命令行参数
}

// Command异步执行，不需要返回值的
func (a *uploadAggregate) HandleCommand(ctx context.Context, cmd eh.Command) (err error) {
	return
}

// HandleEvent 实现 eh.EventHandler，响应来自事件总线的跨域事件。
// Bot 启动 → 确保文件存储根目录已创建。
func (a *uploadAggregate) HandlerType() eh.EventHandlerType {
	return eh.EventHandlerType("files_aggregate")
}

func (a *uploadAggregate) HandleEvent(ctx context.Context, event eh.Event) error {
	switch event.EventType() {
	default:
	}
	return nil
}

// Command同步执行，需要返回值的
func (a *uploadAggregate) DealCommand(ctx context.Context, cmd eh.Command) (interface{}, error) {
	return nil, fmt.Errorf("couldn't Dealer command")
}

func (a *uploadAggregate) ApplyEvent(ctx context.Context, event eh.Event) (err error) {

	return
}

func (a *uploadAggregate) LoginDefaultUploader(parms DefaultUpFlags) (err error) {
	flags, err := parseCfg()
	if err != nil {
		return
	}

	loginUser, _, err := login.LoginByAKToCache(&flags, login.LoginReq{
		AccessKey: flags.AK,
		SecretKey: flags.SK,
	})
	if err != nil {
		err = fmt.Errorf("login.LoginByAKToCache failed: %w", err)
		return
	}

	upCfg := &collector.UpCfg{
		LoginUser:    *loginUser,
		CfgToken:     loginUser.Token,
		ServerURL:    flags.ServerURL,
		DataRootPath: path.Join(flags.DataRootPath, loginUser.DisplayName),
	}

	a.defaultUpCfg = upCfg
	a.defaultFlags = flags
	a.defaultUpFlags = parms

	err = a.StartSyncAllCollector(context.Background())
	if err != nil {
		return
	}

	cltSvc := collector.GetCollectorSvc(flags.AK)
	a.fileCopyTicker = time.NewTicker(time.Duration(flags.Scan) * time.Minute)
	// 先启动日志扇出，保证无 WS 订阅者时 cpFileLogs 也不会被写满而阻塞复制任务
	a.StartFileCopyLogPump()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logs.Errorf("FileCopy Cron panic: %v", r)
			}
		}()
		for range a.fileCopyTicker.C {
			// 如果不复制文件，直接返回
			if !a.defaultUpFlags.CopyFiles {
				a.cpFileLogs <- "agent sync --copy ; 启用文件复制功能"
				continue
			}

			a.cpFileLogs <- "FileCopy Cron start at " + time.Now().Format("2006-01-02 15:04:05")

			tasks, err := cltSvc.FindTasks(a.defaultUpCfg, httpclient.DataToolCfg{
				UploadLimit: a.defaultFlags.UploadLimit,
				UploadStart: a.defaultFlags.UploadStart,
				UploadEnd:   a.defaultFlags.UploadEnd,
			})

			if err != nil {
				logs.Errorf("FileCopy Cron cltSvc FindTasks error: %v", err)
				a.cpFileLogs <- "FileCopy Cron FindTasks error: " + err.Error()
				continue
			}
			equipIns, err := cltSvc.FindInsts()
			if err != nil {
				a.cpFileLogs <- "FileCopy Cron cltSvc FindInsts error: " + err.Error()
				continue
			}

			a.cpFileLogs <- "FileCopy Cron find " + fmt.Sprintf("%d", len(tasks)) + " tasks, " + fmt.Sprintf("%d", len(equipIns)) + " equipIns"
			for _, t := range tasks {
				fileCopyEn := newTaskFileCopyEn(int(t.ID), a.defaultFlags.AK)
				err = fileCopyEn.CopyFiles(t, equipIns, a.cpFileLogs)
				if err != nil {
					a.cpFileLogs <- "FileCopy Cron CopyFiles for task " + fmt.Sprintf("%d", t.ID) + " " + t.Name + " error: " + err.Error()
					logs.Errorf("FileCopy Cron CopyFiles error: %v", err)
				}
			}
		}
	}()

	return
}

func (a *uploadAggregate) FindDefaultUploaderTasks(req collector.UserQuery) (tasks []*collector.TaskItem, err error) {
	cltSvc := collector.GetCollectorSvc(a.defaultFlags.AK)

	var upcfg collector.UpCfg
	upcfg = *a.defaultUpCfg
	upcfg.UserQuery = req

	tasks, err = cltSvc.FindTasks(&upcfg, httpclient.DataToolCfg{
		UploadLimit: a.defaultFlags.UploadLimit,
		UploadStart: a.defaultFlags.UploadStart,
		UploadEnd:   a.defaultFlags.UploadEnd,
	})
	if err != nil {
		logs.Errorf("cltSvc FindTasks error: %v", err)
		return
	}

	return
}

func (a *uploadAggregate) UploadFileNow(req collector.UploadNowReq) (err error) {
	cltSvc := collector.GetCollectorSvc(a.defaultFlags.AK)
	err = cltSvc.UploadFileNow(req, a.defaultUpCfg)
	return
}

func (a *uploadAggregate) UploadUserFileNow(req collector.UploadNowReq, ak string) (err error) {
	flags, err := parseCfg()
	if err != nil {
		return
	}
	loginUser, err := login.CheckAK(ak)
	if err != nil {
		return
	}
	upcfg := &collector.UpCfg{
		LoginUser:    *loginUser,
		CfgToken:     loginUser.Token,
		ServerURL:    flags.ServerURL,
		DataRootPath: path.Join(flags.DataRootPath, loginUser.DisplayName),
	}

	cltSvc := collector.GetCollectorSvc(ak)
	err = cltSvc.UploadFileNow(req, upcfg)
	return
}

func (a *uploadAggregate) GetUserDefaultIni() (ini login.UserIni, err error) {
	return a.defaultFlags, nil
}

func (a *uploadAggregate) SaveUserIni(newCfg login.UserIni) (err error) {
	a.defaultFlags = newCfg
	return
}

func (a *uploadAggregate) FindUserTasks(req collector.UserQuery) (tasks []*collector.TaskItem, err error) {
	flags, err := parseCfg()
	if err != nil {
		return
	}

	loginUser, err := login.CheckAK(req.UserAK)
	if err != nil {
		return
	}

	upcfg := &collector.UpCfg{
		UserQuery:    req,
		LoginUser:    *loginUser,
		CfgToken:     loginUser.Token,
		ServerURL:    flags.ServerURL,
		DataRootPath: path.Join(flags.DataRootPath, loginUser.DisplayName),
	}

	cltSvc := collector.GetCollectorSvc(req.UserAK)
	tasks, err = cltSvc.FindTasks(upcfg, httpclient.DataToolCfg{
		UploadLimit: flags.UploadLimit,
		UploadStart: flags.UploadStart,
		UploadEnd:   flags.UploadEnd,
	})
	if err != nil {
		logs.Errorf("cltSvc FindTasks error: %v", err)
		return
	}

	return
}

func (a *uploadAggregate) SetFileCopyCfgs(ctx context.Context, taskId int, fileCopyCfgs []TaskFileCopyCfg) (err error) {
	fileCopyEn := newTaskFileCopyEn(taskId, a.defaultFlags.AK)

	return fileCopyEn.SetFileCopyCfgs(fileCopyCfgs)
}

func (a *uploadAggregate) GetFileCopyCfgs(ak string, taskId int) (instAtt []TaskFileCopyCfg, err error) {
	if ak == "" {
		ak = a.defaultFlags.AK
	}
	if ak == "" {
		err = fmt.Errorf("AK is empty")
	}
	cltSvc := collector.GetCollectorSvc(ak)
	objs, err := cltSvc.FindInsts()
	if err != nil {
		return
	}

	fileCopyEn := newTaskFileCopyEn(taskId, a.defaultFlags.AK)
	fileCopyCfgs, err := fileCopyEn.GetFileCopyCfgs()
	if err != nil {
		return
	}

	instAtt = make([]TaskFileCopyCfg, 0, len(objs))

	for i := range objs {
		inst := TaskFileCopyCfg{
			ID:             objs[i].ID,
			Name:           objs[i].Name,
			SN:             objs[i].SN,
			Status:         objs[i].Status,
			Description_t:  objs[i].Description_t,
			FileSourcePath: a.defaultFlags.DataRootPath,
		}
		cfg, has := lo.Find(fileCopyCfgs, func(item TaskFileCopyCfg) bool {
			return item.ID == objs[i].ID
		})
		if has {
			inst.FileSourcePath = cfg.FileSourcePath
			inst.IsDelSourceFile = cfg.IsDelSourceFile
			inst.FileRegex = cfg.FileRegex
		}
		instAtt = append(instAtt, inst)
	}
	return
}

func (a *uploadAggregate) StartSyncAllCollector(ctx context.Context) (err error) {
	flags, err := parseCfg()
	if err != nil {
		return
	}
	// 启动第一次同步，后续等待定时器触发
	go a.syncAllCollector(ctx, flags)
	// 定时任务，刷新任务列表
	a.ticker = time.NewTicker(time.Duration(flags.Scan) * time.Minute)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logs.Errorf("SyncAllCollector panic: %v", r)
			}
		}()
		for range a.ticker.C {
			err := a.syncAllCollector(ctx, flags)
			if err != nil {
				logs.Errorf("SyncAllCollector error: %v", err)
			}
		}
	}()
	return
}

func (a *uploadAggregate) syncAllCollector(_ context.Context, flags login.UserIni) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logs.Errorf("SyncAllCollector SyncList And Scan Files panic: %v", r)
		}
	}()

	logs.Infof("SyncAllCollector SyncList And Scan Files")

	staticDash := &DashboardResp{}
	delCollector := []string{}
	collector.Range(func(ak string, svc *collector.CollectorSvc) (stop bool) {
		loginUser, err := login.CheckAK(ak)
		if err != nil {
			delCollector = append(delCollector, ak)
			logs.Errorf("SyncAllCollector Failed to check AK: %v", err)
			return true
		}

		userCfg := userIni2UpCfg(flags, *loginUser)
		userCfg.DataRootPath = path.Join(flags.DataRootPath, loginUser.DisplayName)

		cltSvc := collector.GetCollectorSvc(ak)
		err = cltSvc.SyncList(userCfg, httpclient.DataToolCfg{
			UploadLimit: flags.UploadLimit,
			UploadStart: flags.UploadStart,
			UploadEnd:   flags.UploadEnd,
		})
		if err != nil {
			logs.Errorf("SyncAllCollector SyncList error for AK %s: %v", ak, err)
			return true
		}

		userInfo, err := a.genUserInfo(loginUser, cltSvc, userCfg, httpclient.DataToolCfg{})
		if err != nil {
			logs.Errorf("SyncAllCollector GenUserInfo error for AK %s: %v", ak, err)
			return true
		}
		staticDash.UserInfoList = append(staticDash.UserInfoList, *userInfo)
		staticDash.UpUserNum++

		return true
	})

	a.staticDashVar = staticDash

	return
}
