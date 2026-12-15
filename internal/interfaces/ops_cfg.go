package interfaces

type OpsCfg struct {
	APP_MODE  string `json:"APP_MODE" yaml:"APP_MODE" mapstructure:"APP_MODE"`
	APP_PORT  string `json:"APP_PORT" yaml:"APP_MODE" mapstructure:"APP_PORT"`
	GRPC_PORT string `json:"GRPC_PORT" yaml:"APP_MODE"  mapstructure:"GRPC_PORT"`
	LOG_FILE  string `json:"LOG_FILE" yaml:"APP_MODE" mapstructure:"LOG_FILE"`
}
