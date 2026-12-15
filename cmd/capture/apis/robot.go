package apis

import (
	"embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	tourianv1 "github.com/vlumi/tourian/gen/go/tourian/v1"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/hub"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/transport/ws"
	"gofr.dev/pkg/gofr"
	gofrHTTP "gofr.dev/pkg/gofr/http"
)

//go:embed web/*
var robotAssets embed.FS

func registerRobotRoutes(app *gofr.App, h *hub.Hub) {
	app.GET("/api/v1/robots", func(*gofr.Context) (any, error) {
		return h.Robots(), nil
	})
	app.WebSocket("/api/v1/robots/ws", func(ctx *gofr.Context) (any, error) {
		return robotDetailSocket(ctx, h)
	})
	app.GET("/api/v1/robots/{robotId}", func(ctx *gofr.Context) (any, error) {
		detail, found := h.RobotDetail(ctx.PathParam("robotId"))
		if !found {
			return nil, gofrHTTP.ErrorEntityNotFound{Name: "robot", Value: ctx.PathParam("robotId")}
		}
		return detail, nil
	})
	app.POST("/api/v1/robots/{robotId}/camera", func(ctx *gofr.Context) (any, error) {
		enabled := ctx.Param("enabled") == "true"
		h.WatchVideo(ctx.PathParam("robotId"), "web-detail-"+ctx.PathParam("robotId"), enabled)
		return map[string]bool{"enabled": enabled}, nil
	})
	app.POST("/api/v1/robots/{robotId}/record", recordRobot(h))
	app.UseMiddleware(robotStaticMiddleware())
}

// recordRobot starts or stops an episode on one robot: the service tells the robot to report, and the recorder, which sees the same command, opens or closes the episode that carries it.
func recordRobot(h *hub.Hub) func(*gofr.Context) (any, error) {
	return func(ctx *gofr.Context) (any, error) {
		robotID := ctx.PathParam("robotId")
		if _, found := h.RobotDetail(robotID); !found {
			return nil, gofrHTTP.ErrorEntityNotFound{Name: "robot", Value: robotID}
		}
		var request struct {
			Start  bool   `json:"start"`
			Task   string `json:"task"`
			TaskID string `json:"taskId"`
		}
		if err := ctx.Bind(&request); err != nil {
			return nil, gofrHTTP.ErrorInvalidParam{Params: []string{"body"}}
		}
		h.Record(robotID, request.Start, request.Task, request.TaskID)
		return map[string]any{"robotId": robotID, "start": request.Start}, nil
	}
}

func robotDetailSocket(ctx *gofr.Context, h *hub.Hub) (any, error) {
	var subscribe struct {
		RobotID string `json:"robotId"`
	}
	if err := ctx.Bind(&subscribe); err != nil {
		return nil, nil
	}
	robotID := subscribe.RobotID
	h.WatchVideo(robotID, "web-detail-"+robotID, true)
	if detail, found := h.RobotDetail(robotID); found && detail.VideoFrame != nil {
		initialVideo := robotVideoPayload(&tourianv1.VideoFrame{
			RobotId:  robotID,
			Sequence: detail.VideoFrame.Sequence,
			Width:    detail.VideoFrame.Width,
			Height:   detail.VideoFrame.Height,
			Jpeg:     mustBase64Decode(detail.VideoFrame.JPEGBase64),
		})
		if initialVideo != nil {
			_ = ctx.WriteMessageToSocket(initialVideo)
		}
	}
	events := make(chan map[string]any, 64)
	remove := h.AddTap(func(from hub.Source, env *tourianv1.Envelope) {
		if robotID != "" && hubWSRobotID(env) != robotID {
			return
		}
		var payload map[string]any
		switch message := env.GetMessage().(type) {
		case *tourianv1.Envelope_Observation:
			payload = robotObservationPayload(message.Observation)
		case *tourianv1.Envelope_VideoFrame:
			payload = robotVideoPayload(message.VideoFrame)
		case *tourianv1.Envelope_EpisodeStatus:
			payload = robotEpisodePayload(message.EpisodeStatus)
		default:
			return
		}
		if payload == nil {
			return
		}
		select {
		case events <- payload:
		default:
		}
	})
	defer remove()

	for {
		select {
		case <-ctx.Done():
			return nil, robotSocketClosed("robot detail websocket closed")
		case payload := <-events:
			if err := ctx.WriteMessageToSocket(payload); err != nil {
				return nil, robotSocketClosed("robot detail websocket write failed")
			}
		}
	}
}

func robotSocketClosed(reason string) error {
	return fmt.Errorf("%s: %w", reason, net.ErrClosed)
}

func mustBase64Decode(value string) []byte {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil
	}
	return data
}

func hubWSRobotID(env *tourianv1.Envelope) string {
	return ws.RobotID(env)
}

func robotObservationPayload(observation *tourianv1.Observation) map[string]any {
	if observation == nil {
		return nil
	}
	payload := map[string]any{
		"type":                "observation",
		"timestamp":           time.Now().UTC().Format(time.RFC3339Nano),
		"lastCommandSequence": observation.GetLastCommandSequence(),
		"haltReason":          observation.GetHaltReason().String(),
	}
	if pose := observation.GetPose(); pose != nil {
		payload["pose"] = map[string]any{"position": pose.GetPosition(), "orientation": pose.GetOrientation()}
	}
	if velocity := observation.GetVelocity(); velocity != nil {
		payload["velocity"] = map[string]any{"linear": velocity.GetLinear(), "angular": velocity.GetAngular()}
	}
	if joints := observation.GetJoints(); joints != nil {
		payload["joints"] = map[string]any{
			"name": joints.GetName(), "position": joints.GetPosition(),
			"velocity": joints.GetVelocity(), "effort": joints.GetEffort(),
		}
	}
	if battery := observation.GetBattery(); battery != nil {
		payload["battery"] = map[string]any{"percentage": battery.GetPercentage(), "voltage": battery.GetVoltage()}
	}
	return payload
}

func robotVideoPayload(frame *tourianv1.VideoFrame) map[string]any {
	if frame == nil {
		return nil
	}
	return map[string]any{
		"type":       "video",
		"timestamp":  time.Now().UTC().Format(time.RFC3339Nano),
		"sequence":   frame.GetSequence(),
		"width":      frame.GetWidth(),
		"height":     frame.GetHeight(),
		"jpegBase64": base64.StdEncoding.EncodeToString(frame.GetJpeg()),
	}
}

func robotEpisodePayload(status *tourianv1.EpisodeStatus) map[string]any {
	if status == nil {
		return nil
	}
	return map[string]any{
		"type":        "episode",
		"recording":   status.GetRecording(),
		"episodeId":   status.GetEpisodeId(),
		"startedAt":   status.GetStartedAt().AsTime().Format(time.RFC3339),
		"frames":      status.GetFrames(),
		"videoFrames": status.GetVideoFrames(),
	}
}

func robotStaticMiddleware() func(http.Handler) http.Handler {
	web, _ := fs.Sub(robotAssets, "web")
	fileServer := http.FileServer(http.FS(web))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/web/") || r.URL.Path == "/web" {
				http.StripPrefix("/web", fileServer).ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
