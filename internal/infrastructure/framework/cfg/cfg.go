package cfg

// Provider 是与 GoFr config.Config 兼容的接口
type Provider interface {
	Get(key string) string
	GetOrDefault(key, defaultValue string) string
}

var instance Provider

// Init 在 gofr.New() 之后、业务启动之前调用一次
func Init(c Provider) {
	instance = c
}

// Get 读取配置项，未初始化或键不存在时返回空字符串
func Get(key string) string {
	if instance == nil {
		return ""
	}
	return instance.Get(key)
}

func GetOrDefault(key, defaultValue string) string {
	if instance == nil {
		return defaultValue
	}
	return instance.GetOrDefault(key, defaultValue)
}
