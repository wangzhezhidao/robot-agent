# cmd/capture — 平台服务

Tourian 机器人平台，用 Cobra + GoFr 提供 HTTP/WebSocket 服务：机器人接入、Web 控制台、回合录制与导出，并内置一个 mock 采集后台。

> English: [README.en.md](README.en.md)

## 启动

```powershell
cd cmd/capture      # 必须先切到该目录，GoFr 只读 ./configs/.env
go run .
```

参数见根 [README.md](../../README.md)。启动日志会打印控制台地址、局域网地址和 mock 后台概览。

## 代码结构

| 文件 | 作用 |
| --- | --- |
| `main.go` | Cobra 入口 |
| `apis/route.go` | 组装：hub、录制器、控制器、GoFr 应用、中间件 |
| `apis/robot.go` | 机器人 REST/WebSocket 接口 + 内嵌控制台静态资源 |
| `apis/tourian.go` | 平台原生端点（`/api/robot` 等）与路径分流中间件 |
| `apis/mock_backend.go` | mock 采集后台，实现 `pkg/httpclient.Client` 用到的 5 个接口 |
| `apis/web/` | 控制台页面（`index.html`、`robot-detail.html/js`、`robots.js`、`style.css`），通过 `//go:embed` 打进二进制，改完要重新构建 |

## 接口一览

### 机器人控制台（gofr 路由）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/robots` | 机器人列表 |
| GET | `/api/v1/robots/{robotId}` | 单台机器人详情 |
| WebSocket | `/api/v1/robots/ws` | 订阅观测、视频帧、episode 状态（首帧消息里带 `robotId`） |
| POST | `/api/v1/robots/{robotId}/camera?enabled=true\|false` | 开关该机器人的视频流 |
| POST | `/api/v1/robots/{robotId}/record` | 开始/停止录制，body：`{"start":true,"task":"...","taskId":"..."}` |
| GET | `/web/…` | 内嵌控制台静态资源 |

WebSocket 推送的 `episode` 消息形如：

```json
{"type":"episode","recording":true,"episodeId":"ep-…","startedAt":"…","frames":120,"videoFrames":60}
```

录制语义：`start=true` 让机器人开始上报，录制器同时开启一个 episode；`start=false` 才把这一段落盘成 `episodes/*.jsonl`、`lerobot/tourian/…`、`mcap/*.mcap`。中间状态不保存。

### 平台原生端点

`tourianMiddleware` 的分流规则：`/api/v1/*` 交给 gofr，其它 `/api/*` 交给平台 handler，剩下的交给 gofr。正因为这条规则，根路径挂载的 mock 后台（`/api/v1/…`）才能和机器人接口共存。

| 路径 | 说明 |
| --- | --- |
| `GET /api/robot` | 机器人 WebSocket 接入点（agent 的 rosbridge 适配器连这里） |
| `GET /api/camera` | 相机接入点 |
| `GET /api/console` | 控制台接入点 |
| `GET /api/episodes` | 已录制 episode 的浏览页 |
| `/api/config/…` | 版本化配置读写 |

### mock 采集后台

对应 `pkg/httpclient.Client` 的 5 个调用，返回体固定为 `{"code":0,"message":"","data":…}` 且 HTTP 状态码必须是 200：

| 方法 | 路径 | 对应方法 |
| --- | --- | --- |
| POST | `/api/v1/iam/auth/ak-login` | `LoginByAK` |
| GET | `/api/v1/data/task` | `ListTasks` |
| GET | `/api/v1/equipment/instance` | `ListEquipInsts` |
| POST | `/api/v1/data/task/{taskId}/task-file/upload` | `PushTaskFileV3`（`action=start` / `action=upload`） |
| GET | `/api/v1/data/task/{taskId}/task-file` | `ListTaskFiles` |

要点：

- GoFr 对带返回值的 POST 固定写 201，`mockStatusMd` 中间件只对上述 `/api/v1/data/*` 与 ak-login 路径把 201 改回 200，机器人接口不受影响。
- agent 的分片请求不带 `Content-Type`，GoFr 的 `Bind` 会直接丢弃 body，所以中间件同时用一个计数 reader 把 body 排空，才能算出上传字节数。
- 路径参数必须用 `c.PathParam("taskId")`，`c.Param` 只查 query。
- 种子数据：用户 `mock_collector`（id 1001，可用 `MOCK_USER_ID` / `MOCK_GROUP_ID` 覆盖）、2 个设备实例、3 个任务（active / pending / completed 各一个）。任意非空 AK 都能登录。
- 上传状态落盘在 `<data>/mock/backend.json`，重启后仍能演示「文件已存在」的查重。
- 分片数按 `ceil(文件大小 / 3MiB)` 计算，0 字节文件不会产生任何分片，也就不会被登记。

## 注意

- 服务不做身份认证，默认监听所有网卡，仅限可信网络。
- 静态页面是 `//go:embed` 进去的，改 HTML/JS 后要重新 `go run`。
