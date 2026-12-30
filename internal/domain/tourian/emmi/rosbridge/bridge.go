// Package rosbridge is the robot adapter for a ROS 2 robot reached through rosbridge: the contract on one side, ROS topics as JSON on the other, and the safety behaviors in between, so a robot that has not heard from the operator is told to stop whatever the console is doing.
package rosbridge

import (
	"context"
	"log"
	"time"

	"github.com/coder/websocket"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/emmi"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/transport/ws"
	"google.golang.org/protobuf/proto"
)

// Config is how a rosbridge robot is reached: where its bridge lives, which topics carry what, and the limits the adapter holds itself to.
type Config struct {
	RobotID          string
	Name             string
	RosbridgeURL     string
	CmdVelTopic      string
	OdomTopic        string
	JointStatesTopic string
	BatteryTopic     string
	CameraTopic      string
	RecordTopic      string
	JointNames       []string
	MaxLinear        float64
	MaxAngular       float64
	CommandTimeout   time.Duration
	HeartbeatTimeout time.Duration
	HasCamera        bool
}

func DefaultConfig() Config {
	return Config{
		RobotID:          "ros-1",
		Name:             "ROS 2 robot",
		RosbridgeURL:     "ws://localhost:9090",
		CmdVelTopic:      "/cmd_vel",
		OdomTopic:        "/odom",
		JointStatesTopic: "/joint_states",
		BatteryTopic:     "/battery_state",
		CameraTopic:      "/camera/image/compressed",
		RecordTopic:      "/record_control",
		MaxLinear:        0.5,
		MaxAngular:       1.0,
		CommandTimeout:   500 * time.Millisecond,
		HeartbeatTimeout: time.Second,
	}
}

const (
	publishInterval = 50 * time.Millisecond
	recordTimeout   = time.Second
)

// Run keeps the adapter connected to the robot's rosbridge and to the platform until ctx ends, reconnecting whenever either side drops.
func Run(ctx context.Context, platformURL string, cfg Config) error {
	return emmi.Reconnect(ctx, "rosbridge", func(ctx context.Context) error { return connect(ctx, platformURL, cfg) })
}

// connect bridges one session: both sockets open, the topics claimed, the readers running, until any of them fails.
func connect(ctx context.Context, platformURL string, cfg Config) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ros, _, err := websocket.Dial(ctx, cfg.RosbridgeURL, nil)
	if err != nil {
		return err
	}
	defer func() { _ = ros.CloseNow() }()
	ros.SetReadLimit(24 << 20)
	platform, _, err := websocket.Dial(ctx, platformURL, nil)
	if err != nil {
		return err
	}
	defer func() { _ = platform.CloseNow() }()

	a := newAdapter(cfg, time.Now)
	a.tell = func(ctx context.Context, op operation) error { return writeJSON(ctx, ros, op) }
	defer a.leaveStopped()
	if err := ws.Send(ctx, platform, a.capabilities()); err != nil {
		return err
	}
	var camera *cameraBridge
	if cfg.HasCamera {
		camera, err = openCamera(ctx, platformURL, cfg)
		if err != nil {
			return err
		}
		defer camera.close()
	}
	for _, op := range a.subscriptions() {
		if err := writeJSON(ctx, ros, op); err != nil {
			return err
		}
	}
	log.Printf("rosbridge: %q bridged %s to %s", cfg.RobotID, cfg.RosbridgeURL, platformURL)

	toPlatform := make(chan proto.Message, 64)
	failed := make(chan error, 5)
	go func() { failed <- a.readPlatform(ctx, platform, toPlatform) }()
	// The ROS side is read with a context of its own, so that cancelling ours does not close that socket before the last zero has gone out; closing it on the way out ends the read.
	go func() { failed <- a.readRos(context.Background(), ros, toPlatform, camera) }()
	go func() { failed <- emmi.WriteLoop(ctx, platform, toPlatform) }()
	if camera != nil {
		go func() { failed <- camera.readRequests(ctx) }()
		go func() { failed <- camera.writeFrames(ctx) }()
	}

	ticker := time.NewTicker(publishInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			return err
		case now := <-ticker.C:
			if err := a.publish(ctx, a.tick(now)); err != nil {
				return err
			}
		}
	}
}
