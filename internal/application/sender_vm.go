package application

type MqttMsg struct {
	Topic string `json:"topic" binding:"required"`
	Msg   any    `json:"msg" binding:"required"`
}
