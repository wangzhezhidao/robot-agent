package mqtt_cb

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/google/uuid"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/cfg"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
)

var (
	mqttCbConnMgr *autopaho.ConnectionManager
)

// StartUp initializes the MQTT v5 callback (subscribe-only, auto-reconnect; publishing lives in mqtt_sender).
func StartUp() (err error) {
	if cfg.Get("ENABLE_MQTT_EVENT") != "true" {
		return
	}
	if msgRepos == nil {
		return fmt.Errorf("mqtt_cb repo is not initialized")
	}

	broker := cfg.Get("MQTT_BROKER")
	if broker == "" {
		return fmt.Errorf("MQTT_BROKER is required when MQTT events are enabled")
	}
	if !strings.Contains(broker, "://") {
		broker = "tcp://" + broker
	}
	brokerURL, err := url.Parse(broker)
	if err != nil {
		return fmt.Errorf("parse MQTT_BROKER %s: %w", broker, err)
	}

	clientID := cfg.Get("MQTT_CLIENT_ID")
	if clientID == "" {
		clientID = "robot-infra-cb-" + uuid.NewString()[:11]
	}

	serverTopic := cfg.Get("MQTT_SERVER_TOPIC")
	if serverTopic == "" {
		serverTopic = "robot/server/#"
	}

	subscriptions := []paho.SubscribeOptions{
		// 监听所有客户端上报的数据
		{Topic: serverTopic, QoS: 1},
	}

	cfgOpts := autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{brokerURL},
		KeepAlive:                     20,
		CleanStartOnInitialConnection: true,
		ConnectTimeout:                10 * time.Second,
		ReconnectBackoff:              autopaho.NewExponentialBackoff(time.Second, 30*time.Second, 5*time.Second, 2),
		OnConnectionUp: func(_ *autopaho.ConnectionManager, _ *paho.Connack) {
			logs.Infof("[mqtt_cb] connected to %s", broker)
			// 重新订阅（CleanStart 会导致每次重连后订阅失效）
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := mqttCbConnMgr.Subscribe(ctx, &paho.Subscribe{Subscriptions: subscriptions}); err != nil {
				logs.Errorf("[mqtt_cb] resubscribe error: %v", err)
			} else {
				logs.Infof("[mqtt_cb] subscribed all topics (#)")
			}
		},
		OnConnectError: func(err error) {
			logs.Warnf("[mqtt_cb] connect error: %v", err)
		},
	}
	cfgOpts.ClientConfig.ClientID = clientID
	cfgOpts.ClientConfig.OnClientError = func(err error) {
		logs.Errorf("[mqtt_cb] connection lost: %v", err)
	}
	// 收到客户端上报消息后转存到数据库
	cfgOpts.ClientConfig.OnPublishReceived = []func(paho.PublishReceived) (bool, error){
		func(received paho.PublishReceived) (bool, error) {
			handleUpMsg(received.Packet)
			return true, nil
		},
	}

	mgr, err := autopaho.NewConnection(context.Background(), cfgOpts)
	if err != nil {
		return fmt.Errorf("create MQTT connection: %w", err)
	}
	mqttCbConnMgr = mgr

	// Wait for initial connection (with timeout); the manager handles reconnection afterwards.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = mgr.AwaitConnection(ctx); err != nil {
		return fmt.Errorf("connect to MQTT broker %s: %w", broker, err)
	}

	logs.Infof("[mqtt_cb] ready, broker=%s clientID=%s", broker, clientID)
	return
}

// handleUpMsg 将客户端上报的消息转存到数据库
func handleUpMsg(publish *paho.Publish) {
	defer func() {
		if r := recover(); r != nil {
			logs.Errorf("[mqtt_cb] handleUpMsg panic: %v", r)
		}
	}()
	if publish == nil {
		return
	}

	// en := &UpMsgEn{}
	// if publish.Properties != nil && len(publish.Properties.User) > 0 {
	// 	// MQTT v5 PUBLISH 报文不携带发布方 clientID，读取上报方通过 UserProperty 传入的 clientId
	// 	for _, u := range publish.Properties.User {
	// 		if u.Key == "clientId" {
	// 			en.ClientID = u.Value
	// 			break
	// 		}
	// 	}
	// }
	// en.Topic = publish.Topic
	// en.QOS = publish.QoS
	// en.Payload = string(publish.Payload)

	// num, err := msgRepos.Add(en)
	// if err != nil {
	// 	logs.Errorf("[mqtt_cb] save up msg error, topic=%s: %v", publish.Topic, err)
	// 	return
	// }
	// logs.Infof("[mqtt_cb] saved up msg, topic=%s clientID=%s bytes=%d rows=%d",
	// 	publish.Topic, en.ClientID, len(publish.Payload), num)
}
