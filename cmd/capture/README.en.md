# cmd/capture — platform service

The Tourian robot platform. Cobra + GoFr serving HTTP/WebSocket: robot connectivity, a web console, episode recording and export, plus a built-in mock collection backend.

> 中文版：[README.md](README.md)

## Start

```powershell
cd cmd/capture      # required: GoFr only reads ./configs/.env
go run .
```

Flags are listed in the root [README.md](../../README.md). The startup log prints the console URL, the LAN URL, and a summary of the mock backend.

## Layout

| File | Purpose |
| --- | --- |
| `main.go` | Cobra entry point |
| `apis/route.go` | Wiring: hub, recorder, controllers, GoFr app, middleware |
| `apis/robot.go` | Robot REST/WebSocket endpoints + embedded console assets |
| `apis/tourian.go` | Native platform endpoints (`/api/robot`, …) and the path-routing middleware |
| `apis/mock_backend.go` | Mock collection backend implementing the 5 endpoints used by `pkg/httpclient.Client` |
| `apis/web/` | Console pages (`index.html`, `robot-detail.html/js`, `robots.js`, `style.css`), embedded with `//go:embed`, so edits need a rebuild |

## Endpoints

### Robot console (gofr routes)

| Method | Path | Description |
| --- | --- | --- |
| GET | `/api/v1/robots` | Robot list |
| GET | `/api/v1/robots/{robotId}` | One robot's detail |
| WebSocket | `/api/v1/robots/ws` | Observations, video frames, episode status (first message carries `robotId`) |
| POST | `/api/v1/robots/{robotId}/camera?enabled=true\|false` | Turn that robot's video stream on/off |
| POST | `/api/v1/robots/{robotId}/record` | Start/stop recording, body: `{"start":true,"task":"...","taskId":"..."}` |
| GET | `/web/…` | Embedded console assets |

The `episode` message pushed over the WebSocket looks like:

```json
{"type":"episode","recording":true,"episodeId":"ep-…","startedAt":"…","frames":120,"videoFrames":60}
```

Recording semantics: `start=true` makes the robot report data and opens an episode; only `start=false` flushes it to `episodes/*.jsonl`, `lerobot/tourian/…` and `mcap/*.mcap`. Nothing is persisted in between.

### Native platform endpoints

`tourianMiddleware` routes `/api/v1/*` to gofr, other `/api/*` to the platform handler, and everything else to gofr. That rule is what lets the root-mounted mock backend (`/api/v1/…`) coexist with the robot endpoints.

| Path | Description |
| --- | --- |
| `GET /api/robot` | Robot WebSocket ingress (the agent's rosbridge adapter connects here) |
| `GET /api/camera` | Camera ingress |
| `GET /api/console` | Console ingress |
| `GET /api/episodes` | Browse recorded episodes |
| `/api/config/…` | Versioned configuration read/write |

### Mock collection backend

Matches the five calls made by `pkg/httpclient.Client`. The body is always `{"code":0,"message":"","data":…}` and the HTTP status must be 200:

| Method | Path | Client method |
| --- | --- | --- |
| POST | `/api/v1/iam/auth/ak-login` | `LoginByAK` |
| GET | `/api/v1/data/task` | `ListTasks` |
| GET | `/api/v1/equipment/instance` | `ListEquipInsts` |
| POST | `/api/v1/data/task/{taskId}/task-file/upload` | `PushTaskFileV3` (`action=start` / `action=upload`) |
| GET | `/api/v1/data/task/{taskId}/task-file` | `ListTaskFiles` |

Notes:

- GoFr always answers a POST that returns data with 201, so the `mockStatusMd` middleware rewrites it to 200 — only for the `/api/v1/data/*` and ak-login paths above; robot endpoints are untouched.
- The agent's chunk requests carry no `Content-Type`, so GoFr's `Bind` discards the body. The middleware wraps it in a counting reader and drains it, which is how uploaded bytes are accounted.
- Path variables must be read with `c.PathParam("taskId")`; `c.Param` only looks at the query string.
- Seed data: user `mock_collector` (id 1001, overridable with `MOCK_USER_ID` / `MOCK_GROUP_ID`), 2 equipment instances, 3 tasks (one active, one pending, one completed). Any non-empty AK logs in.
- Upload state persists to `<data>/mock/backend.json`, so the "file already exists" dedup demo survives a restart.
- Chunk count is `ceil(size / 3MiB)`, so a 0-byte file produces no chunk requests and is never registered.

## Caveats

- No authentication, and every interface is bound by default. Trusted networks only.
- The pages are embedded with `//go:embed`; rebuild after editing HTML/JS.
