# cmd/agent — collector on the robot

Runs on the robot: logs in to the collection backend, syncs tasks and equipment instances, scans local files and uploads them in chunks. It can also act as a rosbridge adapter that feeds ROS 2 data into the capture platform.

> 中文版：[README.md](README.md)

## Start

```powershell
cd cmd/agent        # required: GoFr only reads ./configs/.env
go run . sync
```

| Flag | Default | Description |
| --- | --- | --- |
| `-c`, `--copy` | `false` | Scan and copy task files into the local instance directories |

The web port starts at **31010** and increments until a free one is found; on startup it opens `http://localhost:<port>/agent` in the browser.

## Configuration

`configs/.env` (process environment wins — see the root [README.md](../../README.md)):

| Variable | Default | Description |
| --- | --- | --- |
| `SERVER_URL` | required | Collection backend URL |
| `AK` / `SK` | empty | AccessKey / SecretKey |
| `SCAN` | `3` | Scan interval in minutes; must not be 0 |
| `UPLOAD_LIMIT` | `100` | Concurrent upload limit; must not be 0 |
| `UPLOAD_START` / `UPLOAD_END` | empty | Window in which uploads are allowed |
| `DATA_ROOT_PATH` | `./data` | Local data root |
| `NEED_SAMBA` | `-1` | Whether to mount Samba |
| `ENABLE_MQTT_EVENT` | `false` | Publish events over MQTT |
| `MQTT_BROKER` | none | MQTT address |
| `ROSBRIDGE_*` / `TOURIAN_PLATFORM_URL` | see below | rosbridge adapter |

## Local directories

User directories are named after the **login username**, not the display name:

```
<DATA_ROOT_PATH>/<username>/datas/任务{ID}_{task name}/
├── 设备实例{ID}_{instance name}/   # only these files are scanned and uploaded
└── log/
```

Scanning accepts only these extensions: `.hdf5 .zip .gz .tar .7z .rar .mcap .rosbag`. An empty file produces no chunks and is therefore never registered.

## Layout

| File | Purpose |
| --- | --- |
| `main.go` | Cobra entry point (`agent sync`) |
| `apis/sync.go` | The sync command, GoFr app, REST/WebSocket routes, `/agent` static assets |
| `apis/rosbridge.go` | Reads and validates the `ROSBRIDGE_*` settings |
| `apis/web/` | Bundled pages (`index.html` task list, `dashboard.html`, `copy-log.html`, `scan-cfg.css/js`), embedded with `//go:embed` |
| `configs/.env` | Default configuration |

Business logic lives in `internal/`: `internal/application` (use-case orchestration), `internal/domain/upload` (login, scanning, upload, file copy), `internal/domain/tourian` (platform domain models).

## Endpoints exposed by the agent

Used by the bundled pages and by external tooling. Bodies are `{"code":0,"message":"success","data":…}` with HTTP 200:

| Method | Path | Description |
| --- | --- | --- |
| GET | `/api/v1/health` | Health check |
| GET | `/api/v1/tasks?type=&needDuplicate=` | Task list; `needDuplicate=true` includes duplicate information |
| GET | `/api/v1/tasks/{taskId}/fileCopyCfgs` | File-copy config per equipment instance |
| PUT | `/api/v1/tasks/{taskId}/fileCopyCfgs` | Save copy config (source path, delete source, match regex) |
| POST | `/api/v1/tasks/files/upload?taskId=&equipInstId=&fileId=` | Upload one file immediately |
| GET / PUT | `/api/v1/userIni` | Read / save user configuration |
| GET | `/api/v1/dashboard?type=` | Upload dashboard data |
| WebSocket | `/api/v1/chat` | File-copy log event stream |
| GET | `/agent/…` | Bundled pages |

## The rosbridge adapter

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

The agent only reads five of these — `ROSBRIDGE_ENABLED`, `TOURIAN_PLATFORM_URL`, `ROSBRIDGE_COMMAND_TIMEOUT`, `ROSBRIDGE_HEARTBEAT_TIMEOUT`, `ROSBRIDGE_HAS_CAMERA` — and overrides the built-in defaults; the remaining topics and limits already default to the values listed above.

- When enabled, an empty `TOURIAN_PLATFORM_URL`, `ROSBRIDGE_URL` or `ROSBRIDGE_ROBOT_ID`, or a non-positive limit/timeout, makes `sync` fail to start.
- The adapter starts as a goroutine inside GoFr's `OnStart`; panics are recovered and logged. It reconnects whenever the platform or rosbridge drops.
- On shutdown it disconnects and publishes zero velocity to ROS.
- Without real hardware, use `go run ./cmd/rossim` instead (default `:9090`, with `--camera`).

## Testing against the mock backend

To avoid a real backend, use the mock one built into capture — see [../capture/README.en.md](../capture/README.en.md). Point `SERVER_URL` at the capture port, use any non-empty AK/SK, and files land under `data/mock_collector/`.
