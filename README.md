# robot-agent

机器人数据采集与录制平台，包含三个可执行程序：

- **capture** —— 平台服务：机器人接入、Web 控制台、回合（episode）录制，并内置一个 mock 采集后台
- **agent** —— 部署在机器人上的采集端：任务同步、文件扫描与分片上传、rosbridge 适配器
- **rossim** —— 独立的 rosbridge 仿真器，没有真机时用来演示

> English: [README.en.md](README.en.md) · 模块说明：[cmd/capture](cmd/capture/README.md) · [cmd/agent](cmd/agent/README.md)

## 环境要求

- Go 1.27 及以上
- 可选：`ffmpeg`。LeRobot 数据集导出视频时需要，缺失时只写表格、不编码 MP4

## 配置加载方式

两个服务都用 GoFr 读配置，**配置目录固定是「当前工作目录下的 `configs/`」**，所以要先 `cd` 到对应目录再启动，否则 `.env` 不会被读到：

1. 先记录进程已有的环境变量；
2. 加载 `configs/.env`（不覆盖已有环境变量）；
3. 若设置了 `APP_ENV=x`，再用 `configs/.x.env` 覆盖；
4. 最后把第 1 步记录的进程环境变量重新写回。

结论：**进程环境变量 > `configs/.env`**。临时改配置直接在会话里 `export` / `$env:`，不必改仓库文件。

---

## capture：平台服务

```powershell
cd cmd/capture
go run .
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--addr` | `:8080` | HTTP 监听地址。GoFr 绑定所有网卡，端口取这里的数字 |
| `--data` | `data` | 录制数据、配置、mock 后台状态的根目录（相对当前工作目录） |
| `--policy` | 无 | 策略 / 脚本服务地址，可重复指定 |
| `--origins` | 无 | 额外允许的浏览器来源，逗号分隔 |

启动后：

- 机器人列表：`http://localhost:8080/web/`
- 机器人详情：`http://localhost:8080/web/robot-detail.html?robotId=<id>`
  详情页是 2×2 布局 —— 右上实时摄像头、右下单纯 JSON 的节点与观测状态、左下 episodes 列表、左上留白（预留给后续操控按钮）；机器人信息改为点列表/详情后的 info 图标弹窗展示
- 录制开关：详情页的「开始 / 停止」按钮，等价于 `POST /api/v1/robots/{robotId}/record`。开始 = 让机器人上报数据，停止时才把这一段落成 episode / LeRobot / MCAP，未点开始期间不保存
- 内置 mock 后台：`http://localhost:8080/api/v1/...`，见 [cmd/capture/README.md](cmd/capture/README.md)

`--data` 目录的产出：

```
data/
├── episodes/          # 每个回合的 JSONL 原始帧
├── lerobot/tourian/   # LeRobot 3.0 数据集，按机器人分子目录
├── mcap/              # 每个回合一个 .mcap
├── config/            # 版本化配置
└── mock/backend.json  # mock 后台的上传状态，重启后仍能演示查重
```

> capture 自身不做身份认证，且默认监听所有网卡，请只在可信网络中运行。

---

## agent：机器人采集端

```powershell
cd cmd/agent
go run . sync
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-c`, `--copy` | `false` | 扫描并按配置把任务文件复制到本地实例目录 |

启动行为：

- Web 端口从 **31010** 开始探测，被占用就递增到可用端口；页面在 `http://localhost:<端口>/agent`
- 后台周期任务：登录 → 拉采集任务与设备实例 → 扫描实例目录 → 分片上传（`.hdf5 .zip .gz .tar .7z .rar .mcap .rosbag`）

`cmd/agent/configs/.env` 的关键项：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SERVER_URL` | 必填 | 后台地址，指向 capture 时形如 `http://localhost:8080` |
| `AK` / `SK` | 空 | 登录后台的 AccessKey / SecretKey |
| `SCAN` | `3` | 扫描周期，单位分钟，不能为 0 |
| `UPLOAD_LIMIT` | `100` | 并发上传上限，不能为 0 |
| `DATA_ROOT_PATH` | `./data` | 本地数据根目录，实际按用户再分一层 |
| `NEED_SAMBA` | `-1` | 是否挂载 Samba，`-1` 表示不启用 |
| `ENABLE_MQTT_EVENT` | `false` | 是否上报 MQTT 事件 |
| `MQTT_BROKER` | 无 | MQTT 地址，启用事件时才需要 |

本地目录结构（按登录用户名分目录）：

```
data/mock_collector/datas/任务1_桌面抓取-数据采集/
├── 设备实例1_ALOHA-演示双臂/   # 只有实例目录会被扫描上传
└── log/
```

### rosbridge 适配器

让 agent 把机器人上的 ROS 2 直接接入 capture 平台。在 `cmd/agent/configs/.env` 中启用：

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

其中 `ROSBRIDGE_ENABLED`、`TOURIAN_PLATFORM_URL`、`ROSBRIDGE_COMMAND_TIMEOUT`、`ROSBRIDGE_HEARTBEAT_TIMEOUT`、`ROSBRIDGE_HAS_CAMERA` 由 agent 读取并覆盖默认值，其余话题与限幅的默认值就是上面这些。适配器随 GoFr 的 `OnStart` 生命周期启动，平台或 rosbridge 断线时自动重连；agent 停止时会断开连接并向 ROS 发布零速度。

---

## rossim：rosbridge 仿真器

```powershell
go run ./cmd/rossim
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--addr` | `:9090` | rosbridge 监听地址 |
| `--camera` | `true` | 是否从第一个相机发布 JPEG 帧 |

---

## 不依赖外部服务的完整演示

开三个终端。

```powershell
# 1. 平台 + mock 后台
cd cmd/capture
go run . --addr :8099
```

```powershell
# 2. 仿真机器人（agent 的 rosbridge 适配器会连它）
go run ./cmd/rossim
```

```powershell
# 3. 采集端，指向 8099 上的 mock 后台
cd cmd/agent
$env:SERVER_URL = "http://localhost:8099"
$env:AK = "DEMO-AK"
$env:SK = "DEMO-SK"
$env:SCAN = "1"
$env:UPLOAD_LIMIT = "1"
$env:DATA_ROOT_PATH = "./data"
go run . sync
```

然后在 `cmd/agent/data/mock_collector/datas/任务1_桌面抓取-数据采集/设备实例1_ALOHA-演示双臂/` 下放一个**非空**的 `.mcap` 文件，等一个 `SCAN` 周期：agent 会登录、拉任务、分片上传，capture 侧记录该文件；下一个周期返回「文件已存在」的查重结果。

打开 `http://localhost:8099/web/` 进入机器人详情页，点「开始」让机器人上报数据，点「停止」才会把这段保存成 episode / LeRobot / MCAP。

---

## 构建发布包

```bash
bash build_agent.sh      # 交叉编译 agent 到 bin/agent/<os>/<arch>/
bash build_service.sh    # 交叉编译平台服务
```

## 测试

```powershell
go test ./...
```
