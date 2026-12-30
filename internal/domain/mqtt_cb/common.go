package mqtt_cb

// 仓储依赖：由外部（组合根）通过 Init 注入，domain 层不直接依赖基础设施
var msgRepos IMqttUpMsgRepo

// Init 由组合根（startup）在基础设施初始化完成后调用，完成依赖注入。
func Init(repo IMqttUpMsgRepo) {
	msgRepos = repo
}
