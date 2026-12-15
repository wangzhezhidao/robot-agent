# cmd/agent — 机器人采集端

跑在机器人上的采集程序：登录采集后台、同步任务与设备实例、扫描本地文件并分片上传，同时可作为一个 rosbridge 适配器把 ROS 2 数据接入 capture 平台。

> English: [README.en.md](README.en.md)

## 启动

```powershell
cd cmd/agent        # 必须先切到该目录，GoFr 只读 ./configs/.env
go run . sync
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-c`, `--copy` | `false` | 扫描并按配置把任务文件复制到本地实例目录 |

Web 端口从 **31010** 开始探测，被占用就递增，直到找到可用端口；启动成功后会自动打开 `http://localhost:<端口>/agent`。

## 配置

`configs/.env`（进程环境变量优先，用法见根 [README.md](../../README.md)）：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SERVER_URL` | 必填 | 采集后台地址 |
| `AK` / `SK` | 空 | AccessKey / SecretKey |
| `SCAN` | `3` | 扫描周期，单位分钟，不能为 0 |
| `UPLOAD_LIMIT` | `100` | 并发上传上限，不能为 0 |
| `UPLOAD_START` / `UPLOAD_END` | 空 | 允许上传的时间段 |
| `DATA_ROOT_PATH` | `./data` | 本地数据根目录 |
| `NEED_SAMBA` | `-1` | 是否挂载 Samba |
| `ENABLE_MQTT_EVENT` | `false` | 是否上报 MQTT 事件 |
| `MQTT_BROKER` | 无 | MQTT 地址 |
| `ROSBRIDGE_*` / `TOURIAN_PLATFORM_URL` | 见下 | rosbridge 适配器 |

## 本地目录

用户目录用**登录用户名**命名（不是 displayName）：

```
<DATA_ROOT_PATH>/<用户名>/datas/任务{ID}_{任务名}/
├── 设备实例{ID}_{实例名}/   # 只有这里的文件会被扫描上传
└── log/
```

扫描只接受这些扩展名：`.hdf5 .zip .gz .tar .7z .rar .mcap .rosbag`。空文件不会产生分片，也就不会被登记。

## 代码结构

| 文件 | 作用 |
| --- | --- |
| `main.go` | Cobra 入口（`agent sync`） |
| `apis/sync.go` | sync 命令、GoFr 应用、REST/WebSocket 路由、`/agent` 静态资源 |
| `apis/rosbridge.go` | 读取 `ROSBRIDGE_*` 配置并做校验 |
| `apis/web/` | 自带页面（`index.html` 任务列表、`dashboard.html`、`copy-log.html`、`scan-cfg.css/js`），`//go:embed` 打进二进制 |
| `configs/.env` | 默认配置 |

业务逻辑在 `internal/`：`internal/application`（用例编排）、`internal/domain/upload`（登录、扫描、上传、文件复制）、`internal/domain/tourian`（平台相关领域模型）。

## agent 自身暴露的接口

页面和外部工具都用这些接口，返回体是 `{"code":0,"message":"success","data":…}`、HTTP 200：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/health` | 健康检查 |
| GET | `/api/v1/tasks?type=&needDuplicate=` | 任务列表，`needDuplicate=true` 时带上查重信息 |
| GET | `/api/v1/tasks/{taskId}/fileCopyCfgs` | 该任务各设备实例的文件复制配置 |
| PUT | `/api/v1/tasks/{taskId}/fileCopyCfgs` | 保存复制配置（源路径、是否删除源文件、匹配正则） |
| POST | `/api/v1/tasks/files/upload?taskId=&equipInstId=&fileId=` | 立即上传单个文件 |
| GET / PUT | `/api/v1/userIni` | 读取 / 保存用户配置 |
| GET | `/api/v1/dashboard?type=` | 上传看板数据 |
| WebSocket | `/api/v1/chat` | 文件复制日志事件流 |
| GET | `/agent/…` | 自带页面 |

## rosbridge 适配器

```dotenv
ROSBRIDGE_ENABLED=true
TOURIAN_PLATFORM_URL=ws://tourian-host:8080/api/robot
ROSBRIDGE_URL=ws://localhost:9090
ROSBRIDGE_ROBOT_ID=ros-1
ROSBRIDGE_ROBOT_NAME=ROS 2 robot
ROSBRIDGE_CMD_VEL_TOPIC=/cmd_vel
ROSBRIDGE_ODOM_TOPIC=/odom
ROSBRIDGE_JOINT_STATES_TOPIC=/joint_states
ROSBRIDGE_BATTERY_TOPIC=/battery_state
ROSBRIDGE_CAMERA_TOPIC=/camera/image/compressed
ROSBRIDGE_RECORD_TOPIC=/record_control
ROSBRIDGE_JOINT_NAMES=wheel_left,wheel_right
ROSBRIDGE_MAX_LINEAR=0.5
ROSBRIDGE_MAX_ANGULAR=1.0
ROSBRIDGE_COMMAND_TIMEOUT=500ms
ROSBRIDGE_HEARTBEAT_TIMEOUT=1s
ROSBRIDGE_HAS_CAMERA=false
```

agent 只读取 `ROSBRIDGE_ENABLED`、`TOURIAN_PLATFORM_URL`、`ROSBRIDGE_COMMAND_TIMEOUT`、`ROSBRIDGE_HEARTBEAT_TIMEOUT`、`ROSBRIDGE_HAS_CAMERA` 这五个并覆盖内置默认值，其余话题/限幅的默认值就是上面列的那些。

- 启用后若 `TOURIAN_PLATFORM_URL`、`ROSBRIDGE_URL`、`ROSBRIDGE_ROBOT_ID` 为空，或限幅、超时不为正数，`sync` 会直接启动失败。
- 适配器在 GoFr 的 `OnStart` 里以 goroutine 启动，panic 会被吞掉并记日志；平台或 rosbridge 断线时自动重连。
- 停止时会断开连接并向 ROS 发布零速度。
- 没有真机时用 `go run ./cmd/rossim` 顶替（默认 `:9090`，带 `--camera`）。

## 与 mock 后台联调

不想连真实后台时，用 capture 内置的 mock 后台，见 [../capture/README.md](../capture/README.md)。要点：`SERVER_URL` 指向 capture 端口即可，任意非空 AK/SK 都能登录，用户目录会落成 `data/mock_collector/`。
