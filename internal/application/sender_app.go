package application

import (
	"context"

	"github.com/wangzhezhidao/robot-agent/internal/domain/mqtt_sender"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
)

func SendMqttMsg(ctx context.Context, msg MqttMsg) (err error) {
	logs.InfoCtx(ctx, "send mqtt msg to topic ", msg.Topic)
	err = mqtt_sender.Publish(ctx, msg.Topic, msg.Msg)
	if err != nil {
		logs.ErrorCtx(ctx, "send mqtt msg to topic ", msg.Topic, " failed: ", err)
	}
	logs.InfoCtx(ctx, "send mqtt msg to topic ", msg.Topic, " success")

	return
}
