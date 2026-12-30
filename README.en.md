# robot-agent

A robot data-collection and recording platform, built as three binaries:

- **capture** — the platform service: robot connectivity, a web console, episode recording, plus a built-in mock collection backend
- **agent** — runs on the robot: task sync, file scanning and chunked upload, and a rosbridge adapter
- **rossim** — a standalone rosbridge simulator, for demos without real hardware

> 中文版：[README.md](README.md) · Modules: [cmd/capture](cmd/capture/README.en.md) · [cmd/agent](cmd/agent/README.en.md)

## Requirements

- Go 1.27 or newer
- Optional: `ffmpeg`. Needed to encode videos into the LeRobot dataset; without it the tables are still written, only the MP4 is skipped

## How configuration is loaded

Both services use GoFr's config loader, and **the config directory is always `configs/` relative to the current working directory** — so `cd` into the service directory before starting it, otherwise `.env` is never read:

1. the process's existing environment variables are captured;
2. `configs/.env` is loaded (it does not override existing variables);
3. if `APP_ENV=x` is set, `configs/.x.env` overrides it;
4. the variables from step 1 are written back last.

So **process environment > `configs/.env`**. For a one-off change, set the variable in your shell instead of editing the repo.

---

## capture: the platform service

```powershell
cd cmd/capture
go run .
```

| Flag | Default | Description |
| --- | --- | --- |
| `--addr` | `:8080` | HTTP listen address. GoFr binds all interfaces; the port comes from here |
| `--data` | `data` | Root directory for recordings, configuration and mock backend state (relative to the working directory) |
| `--policy` | none | Policy / script server URL; repeat the flag for more than one |
| `--origins` | none | Extra allowed browser origins, comma-separated |

Once running:

- Robot list: `http://localhost:8080/web/`
- Robot detail: `http://localhost:8080/web/robot-detail.html?robotId=<id>`
  A 2×2 layout — live camera top-right, node & observation state as plain JSON bottom-right, episode list bottom-left, top-left left empty for future control buttons. Robot info now opens in a modal behind the info icon instead of occupying a panel.
- Record toggle: the 开始 / 停止 ("start / stop") button on the detail page, backed by `POST /api/v1/robots/{robotId}/record`. Start makes the robot report data; nothing is persisted until you press stop, which is when the episode / LeRobot / MCAP files are written
- Built-in mock backend: `http://localhost:8080/api/v1/...`, see [cmd/capture/README.en.md](cmd/capture/README.en.md)

What lands in the `--data` directory:

```
data/
├── episodes/          # JSONL frames for each episode
├── lerobot/tourian/   # LeRobot 3.0 dataset, one subdirectory per robot
├── mcap/              # one .mcap per episode
├── config/            # versioned configuration
└── mock/backend.json  # mock backend upload state, so dedup survives a restart
```

> capture has no authentication of its own and binds every interface by default. Run it on a trusted network only.

---

## agent: the collector on the robot

```powershell
cd cmd/agent
go run . sync
```

| Flag | Default | Description |
| --- | --- | --- |
| `-c`, `--copy` | `false` | Scan and copy task files into the local instance directories |

On startup:

- The web port starts at **31010** and increments until a free one is found; the UI is at `http://localhost:<port>/agent`
- The background loop: login → fetch tasks and equipment instances → scan instance directories → upload in chunks (`.hdf5 .zip .gz .tar .7z .rar .mcap .rosbag`)

Key entries in `cmd/agent/configs/.env`:

| Variable | Default | Description |
| --- | --- | --- |
| `SERVER_URL` | required | Backend URL; for capture it looks like `http://localhost:8080` |
| `AK` / `SK` | empty | AccessKey / SecretKey used to log in |
| `SCAN` | `3` | Scan interval in minutes; must not be 0 |
| `UPLOAD_LIMIT` | `100` | Concurrent upload limit; must not be 0 |
| `DATA_ROOT_PATH` | `./data` | Local data root, with one more level per user |
| `NEED_SAMBA` | `-1` | Whether to mount Samba; `-1` disables it |
| `ENABLE_MQTT_EVENT` | `false` | Publish events over MQTT |
| `MQTT_BROKER` | none | MQTT address, only needed when events are enabled |

Local layout (directories are keyed by the login username):

```
data/mock_collector/datas/任务1_桌面抓取-数据采集/
├── 设备实例1_ALOHA-演示双臂/   # only instance directories are scanned
└── log/
```

### The rosbridge adapter

Connects the ROS 2 graph on the robot straight into capture. Enable it in `cmd/agent/configs/.env`:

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

Only `ROSBRIDGE_ENABLED`, `TOURIAN_PLATFORM_URL`, `ROSBRIDGE_COMMAND_TIMEOUT`, `ROSBRIDGE_HEARTBEAT_TIMEOUT` and `ROSBRIDGE_HAS_CAMERA` are read by the agent; the remaining topics and limits already default to the values above. The adapter starts with GoFr's `OnStart` lifecycle, reconnects whenever the platform or rosbridge drops, and on shutdown disconnects and publishes zero velocity to ROS.

---

## rossim: the rosbridge simulator

```powershell
go run ./cmd/rossim
```

| Flag | Default | Description |
| --- | --- | --- |
| `--addr` | `:9090` | Address the rosbridge listens on |
| `--camera` | `true` | Publish JPEG frames from the first camera |

---

## Full demo with no external services

Open three terminals.

```powershell
# 1. platform + mock backend
cd cmd/capture
go run . --addr :8099
```

```powershell
# 2. simulated robot (the agent's rosbridge adapter connects to it)
go run ./cmd/rossim
```

```powershell
# 3. collector, pointed at the mock backend on 8099
cd cmd/agent
$env:SERVER_URL = "http://localhost:8099"
$env:AK = "DEMO-AK"
$env:SK = "DEMO-SK"
$env:SCAN = "1"
$env:UPLOAD_LIMIT = "1"
$env:DATA_ROOT_PATH = "./data"
go run . sync
```

Now drop a **non-empty** `.mcap` file into `cmd/agent/data/mock_collector/datas/任务1_桌面抓取-数据采集/设备实例1_ALOHA-演示双臂/` and wait one `SCAN` interval: the agent logs in, fetches tasks and uploads the file in chunks, and capture records it. The next cycle reports it as a duplicate.

Open `http://localhost:8099/web/`, enter the robot detail page and press 开始 to make the robot report data; the episode / LeRobot / MCAP files are only written when you press 停止.

---

## Build release binaries

```bash
bash build_agent.sh      # cross-compiles the agent into bin/agent/<os>/<arch>/
bash build_service.sh    # cross-compiles the platform service
```

## Tests

```powershell
go test ./...
```
