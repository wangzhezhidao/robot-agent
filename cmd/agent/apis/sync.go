package apis

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	utils "github.com/wangzhezhidao/robot-agent/cmd/agent/apis/untils"
	"github.com/wangzhezhidao/robot-agent/internal/application"
	tourianrosbridge "github.com/wangzhezhidao/robot-agent/internal/domain/tourian/emmi/rosbridge"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/cfg"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
	"gofr.dev/pkg/gofr"
)

//go:embed web
var Assets embed.FS

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync related commands",
	Run:   handSync,
}

var copyFiles bool

func init() {
	syncCmd.PersistentFlags().BoolVarP(&copyFiles, "copy", "c", false, "扫描并复制任务文件")
}

func RegisterSyncCommand(parent *cobra.Command) {
	parent.AddCommand(syncCmd)
}

// 函数动词开头，清晰表达功能
func handSync(cmd *cobra.Command, args []string) {
	webPort := 31010
	// 先判断webPort是否被占用，如果被占用则递增webPort直到找到一个可用的端口
	for {
		conn, err := net.Dial("tcp", fmt.Sprintf(":%d", webPort))
		if err != nil {
			// 端口可用，关闭连接并跳出循环
			if conn != nil {
				conn.Close()
			}
			break
		}
		webPort++
	}

	// 设置HTTP服务端口
	os.Setenv("HTTP_PORT", strconv.Itoa(webPort))
	os.Setenv("GOFR_TELEMETRY", "false")
	os.Setenv("METRICS_PORT", "0")
	os.Setenv("ACCESS_CONTROL_ALLOW_HEADERS", "AK, AccessKey, accesskey")

	app := gofr.New()
	cfg.Init(app.Config)
	logs.Init(app.Logger())

	// 嵌入静态文件通过中间件提供服务
	fp, _ := fs.Sub(Assets, "web")
	fileServer := http.FileServer(http.FS(fp))
	app.UseMiddleware(func(inner http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/agent/") || r.URL.Path == "/agent" {
				http.StripPrefix("/agent", fileServer).ServeHTTP(w, r)
				return
			}
			inner.ServeHTTP(w, r)
		})
	})

	app.UseMiddleware(utils.CORSMd)
	// 将 POST 默认的 201 改写为 200，并剥掉 gofr 外层的 {"data":...} 包装
	app.UseMiddleware(utils.CodeMd)
	// app.UseMiddleware(utils.UnwrapDataMd)

	// 定义API接口，获取任务列表

	app.GET("/api/v1/health", func(c *gofr.Context) (any, error) {
		return utils.HandleOkWithData(utils.CommonResponse{
			Code:    0,
			Message: "success",
			Data: utils.HealthResp{
				Status:  "ok",
				RunType: "local",
				Version: "1.0.0",
			},
		})
	})

	app.GET("/api/v1/tasks", func(c *gofr.Context) (any, error) {
		taskType := c.Param("type")
		needDuplicate := c.Param("needDuplicate") == "true"
		objs, err := application.FindDefaultUploaderTasks(application.FindUserTasksVM{
			QueryType:     taskType,
			NeedDuplicate: needDuplicate,
		})
		if err != nil {
			return nil, err
		}
		return utils.HandleOkWithData(utils.ListResponse{
			Data: objs,
		})
	})

	app.GET("/api/v1/tasks/{taskId}/fileCopyCfgs", func(c *gofr.Context) (any, error) {
		taskId := c.PathParam("taskId")
		taskIdInt, _ := strconv.Atoi(taskId)

		objs, err := application.GetFileCopyCfgs("", taskIdInt)
		if err != nil {
			return nil, err
		}

		return utils.HandleOkWithData(utils.ListResponse{
			Data: objs,
		})
	})

	app.PUT("/api/v1/tasks/{taskId}/fileCopyCfgs", func(c *gofr.Context) (any, error) {
		// 解析请求体中的配置项
		var fileCopyCfgs []application.TaskFileCopyCfgVM
		err := c.Bind(&fileCopyCfgs)
		if err != nil {
			return nil, fmt.Errorf("invalid request body: %w", err)
		}

		taskId := c.PathParam("taskId")
		taskIdInt, _ := strconv.Atoi(taskId)

		err = application.SetFileCopyCfgs(c, taskIdInt, fileCopyCfgs)
		if err != nil {
			return nil, err
		}

		return utils.HandleOkWithData(utils.CommonResponse{
			Code: 0,
			Data: "success",
		})
	})

	app.POST("/api/v1/tasks/files/upload", func(c *gofr.Context) (any, error) {
		taskId, _ := strconv.ParseUint(c.Param("taskId"), 10, 64)
		equipInstId, _ := strconv.ParseUint(c.Param("equipInstId"), 10, 64)
		req := collector.UploadNowReq{
			FileId:      c.Param("fileId"),
			TaskId:      uint(taskId),
			EquipInstId: uint(equipInstId),
		}
		err := application.UploadFileNow(req)
		if err != nil {
			return nil, err
		}
		return utils.HandleOkWithData(utils.CommonResponse{
			Code:    0,
			Message: "success",
			Data:    "success",
		})
	})

	app.GET("/api/v1/userIni", func(c *gofr.Context) (any, error) {
		userIni, err := application.GetUserDefaultIni()
		if err != nil {
			return nil, err
		}

		return utils.HandleOkWithData(utils.CommonResponse{
			Code:    0,
			Message: "success",
			Data:    userIni,
		})
	})

	app.PUT("/api/v1/userIni", func(c *gofr.Context) (any, error) {
		// 解析请求体中的配置项
		var newCfg login.UserIni
		err := c.Bind(&newCfg)
		if err != nil {
			return nil, fmt.Errorf("invalid request body: %w", err)
		}
		// 更新全局配置
		err = application.SaveUserIni(newCfg)
		if err != nil {
			return nil, err
		}

		return utils.HandleOkWithData(utils.CommonResponse{
			Code: 0,
			Data: "success",
		})
	})

	app.GET("/api/v1/dashboard", func(c *gofr.Context) (any, error) {
		resp, err := application.Dashboard(c, c.Param("type"))
		if err != nil {
			return nil, err
		}
		return utils.HandleOkWithData(utils.CommonResponse{
			Code:    0,
			Message: "success",
			Data:    resp,
		})
	})

	// WebSocket 路由（GoFr 自动完成握手升级）。
	// 传输层只做协议转换：订阅应用层的文件复制日志事件流，边收客户端指令边向长连接推送。
	app.WebSocket("/api/v1/chat", func(ctx *gofr.Context) (any, error) {
		return chatSocket(ctx)
	})

	// 服务启动成功后自动打开浏览器
	url := fmt.Sprintf("http://localhost:%d/agent", webPort)
	app.OnStart(func(ctx *gofr.Context) error {
		var err error
		rosbridgeSettings, err := loadRosbridgeSettings()
		if err != nil {
			return err
		}
		if rosbridgeSettings.enabled {
			go func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("rosbridge panic: %v", r)
					}
				}()
				if err := tourianrosbridge.Run(ctx.Context, rosbridgeSettings.platformURL, rosbridgeSettings.adapter); err != nil && ctx.Err() == nil {
					log.Printf("rosbridge: %v", err)
				}
			}()
		}

		// 启动默认上传器
		err = application.LoginDefaultUploader(application.DefaultUpFlagsVM{
			CopyFiles: copyFiles,
		})
		if err != nil {
			panic(err)
		}

		switch runtime.GOOS {
		case "windows":
			err = exec.Command("cmd", "/c", "start", url).Start()
		case "darwin":
			err = exec.Command("open", url).Start()
		default:
			err = exec.Command("xdg-open", url).Start()
		}
		if err != nil {
			fmt.Printf("请在浏览器中打开: %s\n", url)
		}
		return nil
	})

	app.Run()
}
