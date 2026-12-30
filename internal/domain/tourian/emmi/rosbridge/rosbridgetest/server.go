// Package rosbridgetest is a simulated ROS 2 robot behind the rosbridge protocol: a differential drive that applies whatever arrives on /cmd_vel, and that keeps its odometry, joints, battery and camera to itself until it is told to record an episode, the way a collection robot does when it is not meant to stream around the clock.
package rosbridgetest

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	tick        = 20 * time.Millisecond
	publishRate = 50 * time.Millisecond
)

// The message types this robot knows, matching what the rosbridge adapter claims when it connects. The first two are written to the robot, the rest are what it writes out.
const (
	twistROS           = "geometry_msgs/msg/Twist"
	recordControlROS   = "tourian_msgs/msg/RecordControl"
	odometryROS        = "nav_msgs/msg/Odometry"
	jointStateROS      = "sensor_msgs/msg/JointState"
	batteryROS         = "sensor_msgs/msg/BatteryState"
	compressedImageROS = "sensor_msgs/msg/CompressedImage"
)

// Server is the simulated robot. Its body moves whenever it is told to; what it reports about that movement waits for an episode to be recording.
type Server struct {
	server *httptest.Server
	cancel context.CancelFunc

	mu        sync.Mutex
	cmd       twist
	x, y      float64
	theta     float64
	wheels    [2]float64
	record    Record
	webcam    *webcam
	camera    *cameraFrame
	cameraSeq uint64
	cameraRun chan struct{}

	wantsCamera bool       // whether this robot owns a camera at all, whatever it has found about it
	device      string     // the camera this robot settled on, empty until an episode goes looking
	cameraMu    sync.Mutex // one lens at a time: an episode opening the camera must not cross paths with the next one closing it
}

// Record is the last episode command the robot was told. While its Start is set the robot is reporting; once it is cleared the robot goes quiet again.
type Record struct {
	Topic   string
	Start   bool
	RobotID string
	Task    string
	TaskID  string
}

// message is one rosbridge frame: an op, a topic, and either the type being claimed or the message being carried.
type message struct {
	Op    string          `json:"op"`
	Topic string          `json:"topic"`
	Type  string          `json:"type"`
	Msg   json.RawMessage `json:"msg"`
}

type vector3 struct{ X, Y, Z float64 }

type twist struct {
	Linear  vector3 `json:"linear"`
	Angular vector3 `json:"angular"`
}

type recordMsg struct {
	Start   bool   `json:"start"`
	RobotID string `json:"robot_id"`
	Task    string `json:"task"`
	TaskID  string `json:"task_id"`
}

type cameraFrame struct {
	jpeg     []byte
	sequence uint64
	stamp    time.Time
}

// Start runs the robot on a port of its own, for tests.
func Start() *Server {
	s := New()
	s.server = httptest.NewServer(s)
	return s
}

// New is the robot without a listener; it serves HTTP wherever it is mounted.
func New() *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{cancel: cancel}
	go s.integrate(ctx)
	return s
}

// NewWithCamera is a robot that owns the first Windows DirectShow camera. Nothing about that camera is touched by this call, not even which camera it is: the lens wakes when an episode starts recording, which is the only reason a robot has to point a camera anywhere.
func NewWithCamera() *Server {
	s := New()
	s.wantsCamera = true
	return s
}

func (s *Server) URL() string { return "ws" + strings.TrimPrefix(s.server.URL, "http") }

func (s *Server) Close() {
	if s.server != nil {
		s.server.Close()
	}
	s.stopCamera()
	s.cancel()
}

// Command is the last twist the robot was told, whether or not it is recording.
func (s *Server) Command() (linear, angular float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd.Linear.X, s.cmd.Angular.Z
}

// Recording is the last episode command the robot was told.
func (s *Server) Recording() Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.record
}

// ServeHTTP runs one rosbridge client against the robot: the topics it claims, and whatever it writes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	adapter := newClient(s, conn)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go adapter.report(ctx)
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var op message
		if json.Unmarshal(data, &op) != nil {
			continue
		}
		switch op.Op {
		case "subscribe", "advertise":
			adapter.claim(op)
		case "publish":
			adapter.receive(op)
		}
	}
}

// client is one adapter's view of the robot: the topics it has claimed, and how far the robot has come in telling it about them.
type client struct {
	robot *Server
	conn  *websocket.Conn

	mu     sync.Mutex
	topics map[string]string
	sent   uint64
}

func newClient(robot *Server, conn *websocket.Conn) *client {
	return &client{robot: robot, conn: conn, topics: map[string]string{}}
}

// claim records the topic and the type it was claimed as, which is also how the robot knows a publish to that topic is meant for it.
func (c *client) claim(op message) {
	c.mu.Lock()
	known := c.topics[op.Topic] == op.Type
	c.topics[op.Topic] = op.Type
	c.mu.Unlock()
	if !known {
		log.Printf("rosbridgetest: %s claimed %s as %s", op.Op, op.Topic, op.Type)
	}
}

// receive is what the robot does with a message written to it: an episode command opens or closes its data path, a twist is something it drives by, and anything else is a topic this robot does not know.
func (c *client) receive(op message) {
	c.mu.Lock()
	kind := c.topics[op.Topic]
	c.mu.Unlock()
	switch kind {
	case recordControlROS:
		var control recordMsg
		if json.Unmarshal(op.Msg, &control) != nil {
			return
		}
		c.robot.setRecording(op.Topic, control)
	case twistROS:
		var t twist
		if json.Unmarshal(op.Msg, &t) != nil {
			return
		}
		c.robot.mu.Lock()
		changed := c.robot.cmd != t
		c.robot.cmd = t
		c.robot.mu.Unlock()
		if changed {
			log.Printf("rosbridgetest: received %s: linear.x=%.3f m/s, angular.z=%.3f rad/s", op.Topic, t.Linear.X, t.Angular.Z)
		}
	default:
		log.Printf("rosbridgetest: publish to %s, which was never claimed", op.Topic)
	}
}

// setRecording is what an episode command does to the robot: starting opens the camera, stopping closes it. Repeating either one changes nothing, since a robot is told to start once and to stop once at most.
func (s *Server) setRecording(topic string, control recordMsg) {
	s.mu.Lock()
	if s.record.Start == control.Start {
		s.mu.Unlock()
		return
	}
	s.record = Record{Topic: topic, Start: control.Start, RobotID: control.RobotID, Task: control.Task, TaskID: control.TaskID}
	s.mu.Unlock()
	log.Printf("rosbridgetest: episode %q recording=%t", control.Task, control.Start)
	if control.Start {
		s.startCamera()
	} else {
		s.stopCamera()
	}
}

// report is the robot's data path for one adapter, and it is silent while no episode is recording.
func (c *client) report(ctx context.Context) {
	ticker := time.NewTicker(publishRate)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for topic, msg := range c.messages(now) {
				data, _ := json.Marshal(message{Op: "publish", Topic: topic, Msg: msg})
				if c.conn.Write(ctx, websocket.MessageText, data) != nil {
					return
				}
			}
		}
	}
}

// messages is what this adapter is owed right now: nothing at all while the robot is idle, and only the topics it subscribed to once an episode is recording.
func (c *client) messages(now time.Time) map[string]json.RawMessage {
	c.mu.Lock()
	watched := make(map[string]string, len(c.topics))
	for topic, kind := range c.topics {
		if kind != twistROS && kind != recordControlROS {
			watched[topic] = kind
		}
	}
	c.mu.Unlock()

	s := c.robot
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.record.Start || len(watched) == 0 {
		return nil
	}
	header := map[string]any{"stamp": rosStamp(now), "frame_id": "odom"}
	made := map[string]map[string]any{}
	for topic, kind := range watched {
		switch kind {
		case odometryROS:
			made[topic] = map[string]any{
				"header": header, "child_frame_id": "base_link",
				"pose":  map[string]any{"pose": map[string]any{"position": map[string]float64{"x": s.x, "y": s.y, "z": 0}, "orientation": map[string]float64{"x": 0, "y": 0, "z": math.Sin(s.theta / 2), "w": math.Cos(s.theta / 2)}}},
				"twist": map[string]any{"twist": s.cmd},
			}
		case jointStateROS:
			made[topic] = map[string]any{"header": header, "name": []string{"wheel_left", "wheel_right"}, "position": []float64{s.wheels[0], s.wheels[1]}, "velocity": []float64{}, "effort": []float64{}}
		case batteryROS:
			made[topic] = map[string]any{"header": header, "voltage": 12.1, "percentage": 0.8}
		case compressedImageROS:
			if s.camera == nil || s.camera.sequence <= c.sent {
				continue
			}
			c.sent = s.camera.sequence
			made[topic] = map[string]any{
				"header": map[string]any{"stamp": rosStamp(s.camera.stamp), "frame_id": "camera"},
				"format": "jpeg",
				"data":   s.camera.jpeg,
			}
		}
	}
	messages := make(map[string]json.RawMessage, len(made))
	for topic, msg := range made {
		messages[topic], _ = json.Marshal(msg)
	}
	return messages
}

func rosStamp(now time.Time) map[string]int64 {
	return map[string]int64{"sec": now.Unix(), "nanosec": int64(now.Nanosecond())}
}

// integrate is the robot's body obeying the twist it was last told, recording or not: a drive that stopped moving between episodes would be a strange robot indeed.
func (s *Server) integrate(ctx context.Context) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			dt := tick.Seconds()
			s.theta += s.cmd.Angular.Z * dt
			s.x += s.cmd.Linear.X * math.Cos(s.theta) * dt
			s.y += s.cmd.Linear.X * math.Sin(s.theta) * dt
			s.wheels[0] += (s.cmd.Linear.X - s.cmd.Angular.Z*0.2) / 0.1 * dt
			s.wheels[1] += (s.cmd.Linear.X + s.cmd.Angular.Z*0.2) / 0.1 * dt
			s.mu.Unlock()
		}
	}
}

// startCamera wakes the lens, if this robot has one. Nothing about the camera happens before an episode asks for pictures, not even the search for it, because looking for a camera is itself enough to wake one up. It is called with no lock held, since finding and opening a lens takes a moment and the robot should keep driving through it.
func (s *Server) startCamera() {
	s.cameraMu.Lock()
	defer s.cameraMu.Unlock()

	s.mu.Lock()
	wanted, device, busy := s.wantsCamera, s.device, s.webcam != nil || s.cameraRun != nil
	s.mu.Unlock()
	if !wanted || busy {
		return
	}
	if device == "" {
		found, err := findCamera(context.Background())
		if err != nil {
			log.Printf("rosbridgetest: finding a camera: %v", err)
			return
		}
		device = found
		s.mu.Lock()
		s.device = device
		s.mu.Unlock()
	}
	webcam, err := startCamera(context.Background(), device)
	if err != nil {
		log.Printf("rosbridgetest: opening camera: %v", err)
		return
	}
	done := make(chan struct{})
	s.mu.Lock()
	s.webcam, s.cameraRun = webcam, done
	s.mu.Unlock()
	go func() {
		defer close(done)
		if err := webcam.run(s.setCameraFrame); err != nil {
			log.Printf("rosbridgetest: camera capture stopped: %v", err)
		}
		s.mu.Lock()
		if s.webcam == webcam {
			s.webcam, s.cameraRun, s.camera = nil, nil, nil
		}
		s.mu.Unlock()
	}()
	log.Printf("rosbridgetest: camera %q opened for the episode", device)
}

// stopCamera puts the lens back to sleep and waits for the capture to be gone, so that a robot told to stop recording has really stopped. It waits its turn behind an opening camera, so that a stop arriving mid-flight closes the lens that is on its way rather than leaving it running.
func (s *Server) stopCamera() {
	s.cameraMu.Lock()
	defer s.cameraMu.Unlock()
	s.mu.Lock()
	webcam, done := s.webcam, s.cameraRun
	s.webcam, s.cameraRun, s.camera = nil, nil, nil
	s.mu.Unlock()
	if webcam == nil {
		return
	}
	webcam.stop()
	<-done
	log.Println("rosbridgetest: camera closed with the episode")
}

// setCameraFrame keeps the newest picture the lens has produced, which is all a console watching from the side can use anyway.
func (s *Server) setCameraFrame(data []byte) error {
	if err := decodeJPEG(data); err != nil {
		return err
	}
	s.mu.Lock()
	s.cameraSeq++
	s.camera = &cameraFrame{jpeg: data, sequence: s.cameraSeq, stamp: time.Now()}
	s.mu.Unlock()
	return nil
}
