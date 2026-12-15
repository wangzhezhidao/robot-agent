package mqtt_sender

import (
	"context"
	"encoding/json"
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
	mqttConnMgr *autopaho.ConnectionManager
)

// StartUp initializes the MQTT v5 sender (publish-only, auto-reconnect; subscribing lives in mqtt_cb).
func StartUp() (err error) {
	if cfg.Get("ENABLE_MQTT_EVENT") != "true" {
		return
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
		clientID = "robot-infra-sender-" + uuid.NewString()[:11]
	}

	cfgOpts := autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{brokerURL},
		KeepAlive:                     20,
		CleanStartOnInitialConnection: true,
		ConnectTimeout:                10 * time.Second,
		ReconnectBackoff:              autopaho.NewExponentialBackoff(time.Second, 30*time.Second, 5*time.Second, 2),
		OnConnectionUp: func(_ *autopaho.ConnectionManager, _ *paho.Connack) {
			logs.Infof("[mqtt_sender] connected to %s", broker)
		},
		OnConnectError: func(err error) {
			logs.Warnf("[mqtt_sender] connect error: %v", err)
		},
	}
	cfgOpts.ClientConfig.OnClientError = func(err error) {
		logs.Errorf("[mqtt_sender] connection lost: %v", err)
	}

	mgr, err := autopaho.NewConnection(context.Background(), cfgOpts)
	if err != nil {
		return fmt.Errorf("create MQTT connection: %w", err)
	}

	// Wait for initial connection (with timeout); the manager handles reconnection afterwards.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = mgr.AwaitConnection(ctx); err != nil {
		return fmt.Errorf("connect to MQTT broker %s: %w", broker, err)
	}

	mqttConnMgr = mgr
	logs.Infof("[mqtt_sender] ready, broker=%s clientID=%s", broker, clientID)
	return
}

// PublishOption optional settings for publishing.
type PublishOption struct {
	QOS    byte
	Retain bool
}

// Publish sends a message to all clients subscribed to the topic.
// payload accepts []byte / string / any JSON-marshalable value.
func Publish(ctx context.Context, topic string, payload any, opts ...PublishOption) (err error) {
	if mqttConnMgr == nil {
		return fmt.Errorf("mqtt sender is not initialized")
	}
	if topic == "" {
		return fmt.Errorf("topic is required")
	}

	opt := PublishOption{QOS: 0}
	if len(opts) > 0 {
		opt = opts[0]
	}

	body, err := marshalPayload(payload)
	if err != nil {
		return fmt.Errorf("marshal mqtt payload: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if _, err = mqttConnMgr.Publish(ctx, &paho.Publish{
		Topic:   topic,
		QoS:     opt.QOS,
		Retain:  opt.Retain,
		Payload: body,
	}); err != nil {
		return fmt.Errorf("publish to topic %s: %w", topic, err)
	}

	logs.Debugf("[mqtt_sender] published topic=%s qos=%d retain=%v bytes=%d", topic, opt.QOS, opt.Retain, len(body))
	return
}

// PublishWithEnvelope publishes a message wrapped in a common envelope (event type + timestamp)
// so subscribers can parse and deduplicate uniformly.
func PublishWithEnvelope(ctx context.Context, topic string, eventType string, payload any, opts ...PublishOption) error {
	envelope := map[string]any{
		"event":     eventType,
		"data":      payload,
		"timestamp": time.Now().UnixMilli(),
	}
	return Publish(ctx, topic, envelope, opts...)
}

func marshalPayload(payload any) ([]byte, error) {
	switch v := payload.(type) {
	case nil:
		return []byte{}, nil
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return json.Marshal(v)
	}
}
