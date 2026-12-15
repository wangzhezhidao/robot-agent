package apis

import (
	"fmt"
	"strconv"
	"time"

	tourianrosbridge "github.com/wangzhezhidao/robot-agent/internal/domain/tourian/emmi/rosbridge"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/cfg"
)

type rosbridgeSettings struct {
	enabled     bool
	platformURL string
	adapter     tourianrosbridge.Config
}

func loadRosbridgeSettings() (rosbridgeSettings, error) {
	enabled, err := strconv.ParseBool(cfg.GetOrDefault("ROSBRIDGE_ENABLED", "false"))
	if err != nil {
		return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_ENABLED is not a boolean: %w", err)
	}

	defaults := tourianrosbridge.DefaultConfig()
	settings := rosbridgeSettings{
		enabled:     enabled,
		platformURL: cfg.GetOrDefault("TOURIAN_PLATFORM_URL", "ws://localhost:8080/api/robot"),
		adapter:     defaults,
	}

	if value := cfg.Get("ROSBRIDGE_COMMAND_TIMEOUT"); value != "" {
		settings.adapter.CommandTimeout, err = time.ParseDuration(value)
		if err != nil {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_COMMAND_TIMEOUT is invalid: %w", err)
		}
	}
	if value := cfg.Get("ROSBRIDGE_HEARTBEAT_TIMEOUT"); value != "" {
		settings.adapter.HeartbeatTimeout, err = time.ParseDuration(value)
		if err != nil {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_HEARTBEAT_TIMEOUT is invalid: %w", err)
		}
	}
	if value := cfg.Get("ROSBRIDGE_HAS_CAMERA"); value != "" {
		settings.adapter.HasCamera, err = strconv.ParseBool(value)
		if err != nil {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_HAS_CAMERA is not a boolean: %w", err)
		}
	}

	if settings.enabled {
		if settings.platformURL == "" {
			return rosbridgeSettings{}, fmt.Errorf("TOURIAN_PLATFORM_URL is empty")
		}
		if settings.adapter.RosbridgeURL == "" {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_URL is empty")
		}
		if settings.adapter.RobotID == "" {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_ROBOT_ID is empty")
		}
		if settings.adapter.MaxLinear <= 0 || settings.adapter.MaxAngular <= 0 {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_MAX_LINEAR and ROSBRIDGE_MAX_ANGULAR must be greater than zero")
		}
		if settings.adapter.CommandTimeout <= 0 || settings.adapter.HeartbeatTimeout <= 0 {
			return rosbridgeSettings{}, fmt.Errorf("ROSBRIDGE_COMMAND_TIMEOUT and ROSBRIDGE_HEARTBEAT_TIMEOUT must be greater than zero")
		}
	}

	return settings, nil
}
