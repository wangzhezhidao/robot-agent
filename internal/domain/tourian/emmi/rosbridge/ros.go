package rosbridge

import (
	"context"
	"encoding/json"
	"time"

	"github.com/coder/websocket"
)

// writeJSON sends one rosbridge frame: rosbridge answers with a JSON object per text frame, so anything the adapter wants the robot to do becomes one of these.
func writeJSON(ctx context.Context, conn *websocket.Conn, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, data)
}

// publishOp is the frame that puts a message on a topic.
func publishOp(topic string, msg json.RawMessage) operation {
	return operation{Op: "publish", Topic: topic, Msg: msg}
}

func mustJSON(value any) json.RawMessage {
	data, _ := json.Marshal(value)
	return data
}

// rosStamp turns a time into the stamp ROS messages carry.
func rosStamp(now time.Time) rosTime {
	return rosTime{Sec: now.Unix(), Nanosec: int64(now.Nanosecond())}
}
