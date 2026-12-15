package rosbridge

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
	tourianv1 "github.com/vlumi/tourian/gen/go/tourian/v1"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/emmi"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/emmi/safety"
	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/transport/ws"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// adapter is the robot's state as this process holds it: what the console last asked for, what the robot last reported, and whether either of them is still being heard from.
type adapter struct {
	cfg   Config
	now   func() time.Time
	guard *safety.Guard

	mu           sync.Mutex
	commanded    twist
	lastSequence uint64
	halt         tourianv1.HaltReason
	joints       *tourianv1.JointState
	battery      *tourianv1.Battery
	recording    bool

	tell func(ctx context.Context, op operation) error // writing to the robot's rosbridge socket, set once it exists
}

func newAdapter(cfg Config, now func() time.Time) *adapter {
	return &adapter{
		cfg:   cfg,
		now:   now,
		guard: safety.New(cfg.CommandTimeout, cfg.HeartbeatTimeout),
		halt:  tourianv1.HaltReason_HALT_REASON_DEAD_MAN,
	}
}

func (a *adapter) capabilities() *tourianv1.Capabilities {
	return &tourianv1.Capabilities{
		RobotId:          a.cfg.RobotID,
		Name:             a.cfg.Name,
		JointNames:       a.cfg.JointNames,
		VelocityLimits:   &tourianv1.VelocityLimits{MaxLinear: a.cfg.MaxLinear, MaxAngular: a.cfg.MaxAngular},
		CommandTimeout:   durationpb.New(a.cfg.CommandTimeout),
		HeartbeatTimeout: durationpb.New(a.cfg.HeartbeatTimeout),
		HasCamera:        a.cfg.HasCamera,
	}
}

// subscriptions is what the robot's bridge is told about: the topics this adapter writes to and the ones it reads from.
func (a *adapter) subscriptions() []operation {
	ops := []operation{
		{Op: "advertise", Topic: a.cfg.CmdVelTopic, Type: twistType},
		{Op: "subscribe", Topic: a.cfg.OdomTopic, Type: odometryType},
		{Op: "subscribe", Topic: a.cfg.JointStatesTopic, Type: jointStateType},
		{Op: "subscribe", Topic: a.cfg.BatteryTopic, Type: batteryType},
		{Op: "advertise", Topic: a.cfg.RecordTopic, Type: recordControlType},
	}
	if a.cfg.HasCamera {
		ops = append(ops, operation{Op: "subscribe", Topic: a.cfg.CameraTopic, Type: compressedImageType})
	}
	return ops
}

// publish is the heartbeat of driving: what goes to /cmd_vel now. ROS robots are told every tick, since many stop on their own when the topic goes quiet and none should have to.
func (a *adapter) publish(ctx context.Context, t twist) error {
	return a.tell(ctx, publishOp(a.cfg.CmdVelTopic, mustJSON(t)))
}

// tick is the twist to send now: the commanded one while the operator is heard, zero as soon as not.
func (a *adapter) tick(now time.Time) twist {
	halt := a.guard.Halt(now)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.halt = halt
	if halt != tourianv1.HaltReason_HALT_REASON_UNSPECIFIED {
		return twist{}
	}
	return a.commanded
}

func (a *adapter) command(cmd *tourianv1.VelocityCommand) *tourianv1.CommandAck {
	now := a.now()
	a.mu.Lock()
	a.commanded = twist{
		Linear:  vector3{X: emmi.Clamp(cmd.GetTwist().GetLinear().GetX(), a.cfg.MaxLinear)},
		Angular: vector3{Z: emmi.Clamp(cmd.GetTwist().GetAngular().GetZ(), a.cfg.MaxAngular)},
	}
	a.lastSequence = cmd.GetSequence()
	a.mu.Unlock()
	a.guard.Command(now)
	return &tourianv1.CommandAck{
		Header:       &tourianv1.Header{Stamp: timestamppb.New(now)},
		RobotId:      a.cfg.RobotID,
		Sequence:     cmd.GetSequence(),
		CommandStamp: cmd.GetHeader().GetStamp(),
	}
}

func (a *adapter) stop() {
	a.guard.Stop()
	a.mu.Lock()
	a.commanded = twist{}
	a.halt = tourianv1.HaltReason_HALT_REASON_EMERGENCY_STOP
	a.mu.Unlock()
}

// record is what the adapter does with an episode command: the task travels with the intent so a node on the robot can name the recording it is making. Telling the robot is best effort, and the platform records the episode whether or not the robot was reached.
func (a *adapter) record(ctx context.Context, request *tourianv1.RecordRequest) {
	if a.tell == nil || a.cfg.RecordTopic == "" {
		return
	}
	control := recordControl{
		Header:  rosHeader{Stamp: rosStamp(a.now())},
		Start:   request.GetStart(),
		RobotID: request.GetRobotId(),
		Task:    request.GetTask(),
		TaskID:  request.GetTaskId(),
	}
	a.mu.Lock()
	a.recording = control.Start
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()
	if err := a.tell(ctx, publishOp(a.cfg.RecordTopic, mustJSON(control))); err != nil {
		log.Printf("rosbridge: %q record control for %q: %v", a.cfg.RobotID, control.TaskID, err)
	}
}

// leaveStopped is the adapter's last word to the robot on the way out, whatever the reason: a plain ROS robot would otherwise keep the last twist it was told, and a recorder it was told to start would keep running.
func (a *adapter) leaveStopped() {
	a.mu.Lock()
	recording := a.recording
	a.commanded = twist{}
	a.recording = false
	a.mu.Unlock()
	if a.tell == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := a.tell(ctx, publishOp(a.cfg.CmdVelTopic, mustJSON(twist{}))); err != nil {
		return
	}
	if recording {
		control := recordControl{Header: rosHeader{Stamp: rosStamp(a.now())}, Start: false, RobotID: a.cfg.RobotID}
		_ = a.tell(ctx, publishOp(a.cfg.RecordTopic, mustJSON(control)))
	}
}

func (a *adapter) observation(odom odometry) *tourianv1.Observation {
	a.mu.Lock()
	defer a.mu.Unlock()
	at := odom.Header.Stamp.Time()
	if at.IsZero() {
		at = a.now()
	}
	pose := odom.Pose.Pose
	return &tourianv1.Observation{
		Header:  &tourianv1.Header{Stamp: timestamppb.New(at), FrameId: odom.Header.FrameID},
		RobotId: a.cfg.RobotID,
		Pose: &tourianv1.Pose{
			Position:    &tourianv1.Point{X: pose.Position.X, Y: pose.Position.Y, Z: pose.Position.Z},
			Orientation: &tourianv1.Quaternion{X: pose.Orientation.X, Y: pose.Orientation.Y, Z: pose.Orientation.Z, W: pose.Orientation.W},
		},
		Velocity: &tourianv1.Twist{
			Linear:  &tourianv1.Vector3{X: odom.Twist.Twist.Linear.X, Y: odom.Twist.Twist.Linear.Y, Z: odom.Twist.Twist.Linear.Z},
			Angular: &tourianv1.Vector3{X: odom.Twist.Twist.Angular.X, Y: odom.Twist.Twist.Angular.Y, Z: odom.Twist.Twist.Angular.Z},
		},
		Joints:              a.joints,
		Battery:             a.battery,
		LastCommandSequence: a.lastSequence,
		HaltReason:          a.halt,
	}
}

// readPlatform takes what the console asks for and turns it into what this robot does.
func (a *adapter) readPlatform(ctx context.Context, conn *websocket.Conn, out chan<- proto.Message) error {
	for {
		env, err := ws.Receive(ctx, conn)
		if err != nil {
			return err
		}
		switch m := env.GetMessage().(type) {
		case *tourianv1.Envelope_VelocityCommand:
			select {
			case out <- a.command(m.VelocityCommand):
			case <-ctx.Done():
				return ctx.Err()
			}
		case *tourianv1.Envelope_Heartbeat:
			a.guard.Heartbeat(a.now())
		case *tourianv1.Envelope_Stop:
			a.stop()
		case *tourianv1.Envelope_RecordRequest:
			a.record(ctx, m.RecordRequest)
		}
	}
}

// readRos takes what the robot reports and turns it into what the console is told.
func (a *adapter) readRos(ctx context.Context, conn *websocket.Conn, out chan<- proto.Message, camera *cameraBridge) error {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var op operation
		if err := json.Unmarshal(data, &op); err != nil || op.Op != "publish" {
			continue
		}
		switch op.Topic {
		case a.cfg.OdomTopic:
			var odom odometry
			if json.Unmarshal(op.Msg, &odom) == nil {
				select {
				case out <- a.observation(odom):
				default:
				}
			}
		case a.cfg.JointStatesTopic:
			var joints jointState
			if json.Unmarshal(op.Msg, &joints) == nil {
				a.mu.Lock()
				a.joints = &tourianv1.JointState{Name: joints.Name, Position: joints.Position, Velocity: joints.Velocity, Effort: joints.Effort}
				a.mu.Unlock()
			}
		case a.cfg.BatteryTopic:
			var battery batteryState
			if json.Unmarshal(op.Msg, &battery) == nil {
				a.mu.Lock()
				a.battery = &tourianv1.Battery{Percentage: battery.Percentage, Voltage: battery.Voltage}
				a.mu.Unlock()
			}
		case a.cfg.CameraTopic:
			if camera != nil {
				var image compressedImage
				if err := json.Unmarshal(op.Msg, &image); err != nil {
					log.Printf("rosbridge: decoding camera message on %s: %v", a.cfg.CameraTopic, err)
					continue
				}
				frame, err := videoFrame(a.cfg.RobotID, camera.sequence.Add(1), image, a.now())
				if err != nil {
					log.Printf("rosbridge: invalid camera frame on %s: %v", a.cfg.CameraTopic, err)
					continue
				}
				camera.offer(frame)
			}
		}
	}
}
