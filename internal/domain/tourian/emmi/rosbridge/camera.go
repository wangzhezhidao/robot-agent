package rosbridge

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	tourianv1 "github.com/vlumi/tourian/gen/go/tourian/v1"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/transport/ws"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// cameraBridge is how the adapter's pictures reach the console. rosbridge carries JPEGs at whatever rate the robot publishes them while the console asks for them on its own socket, so the bridge keeps only the newest frame and drops what nobody has asked for yet.
type cameraBridge struct {
	conn     *websocket.Conn
	enabled  atomic.Bool
	sequence atomic.Uint64
	frames   chan *tourianv1.VideoFrame
}

// openCamera announces this robot's camera to the platform and returns the bridge that feeds it. The camera rides its own socket because frames travel as protobuf, not as rosbridge JSON.
func openCamera(ctx context.Context, platformURL string, cfg Config) (*cameraBridge, error) {
	endpoint, err := cameraEndpoint(platformURL)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.Dial(ctx, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if err := ws.Send(ctx, conn, &tourianv1.CameraAnnounce{
		RobotId: cfg.RobotID,
		Name:    cfg.Name,
		Kinds:   []tourianv1.VideoKind{tourianv1.VideoKind_VIDEO_KIND_MJPEG},
	}); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	return &cameraBridge{conn: conn, frames: make(chan *tourianv1.VideoFrame, 1)}, nil
}

func (camera *cameraBridge) close() {
	_ = camera.conn.CloseNow()
}

// cameraEndpoint is the platform's camera route beside the robot route it was given.
func cameraEndpoint(robotEndpoint string) (string, error) {
	endpoint, err := url.Parse(robotEndpoint)
	if err != nil {
		return "", fmt.Errorf("rosbridge: parse platform URL: %w", err)
	}
	if !strings.HasSuffix(endpoint.Path, "/api/robot") {
		return "", fmt.Errorf("rosbridge: platform URL %q must end in /api/robot to enable its camera endpoint", robotEndpoint)
	}
	endpoint.Path = strings.TrimSuffix(endpoint.Path, "robot") + "camera"
	return endpoint.String(), nil
}

// readRequests watches the console's camera on and off.
func (camera *cameraBridge) readRequests(ctx context.Context) error {
	for {
		env, err := ws.Receive(ctx, camera.conn)
		if err != nil {
			return err
		}
		if request := env.GetVideoRequest(); request != nil && request.GetKind() == tourianv1.VideoKind_VIDEO_KIND_MJPEG {
			camera.enabled.Store(request.GetEnabled())
		}
	}
}

// writeFrames sends a frame out while the console wants them, and never lets a slow console stall the bridge.
func (camera *cameraBridge) writeFrames(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case frame := <-camera.frames:
			if !camera.enabled.Load() {
				continue
			}
			writeCtx, cancel := context.WithTimeout(ctx, time.Second)
			err := ws.Send(writeCtx, camera.conn, frame)
			cancel()
			if err != nil {
				return err
			}
		}
	}
}

// videoFrame turns a CompressedImage off the ROS side into the frame the console is given, rejecting anything that is not the JPEG it promised.
func videoFrame(robotID string, sequence uint64, image compressedImage, now time.Time) (*tourianv1.VideoFrame, error) {
	format := strings.ToLower(image.Format)
	if !strings.Contains(format, "jpeg") && !strings.Contains(format, "jpg") {
		return nil, fmt.Errorf("expected JPEG, got format %q", image.Format)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(image.Data))
	if err != nil {
		return nil, fmt.Errorf("decode JPEG: %w", err)
	}
	stamp := image.Header.Stamp.Time()
	if stamp.IsZero() {
		stamp = now
	}
	frameID := image.Header.FrameID
	if frameID == "" {
		frameID = "camera"
	}
	return &tourianv1.VideoFrame{
		Header:   &tourianv1.Header{Stamp: timestamppb.New(stamp), FrameId: frameID},
		RobotId:  robotID,
		Sequence: sequence,
		Jpeg:     image.Data,
		Width:    uint32(config.Width),
		Height:   uint32(config.Height),
	}, nil
}

// offer hands over the newest frame, dropping the one it replaces: a console that is behind should see where the robot is now, not where it was.
func (camera *cameraBridge) offer(frame *tourianv1.VideoFrame) {
	select {
	case camera.frames <- frame:
	default:
		select {
		case <-camera.frames:
		default:
		}
		select {
		case camera.frames <- frame:
		default:
		}
	}
}
