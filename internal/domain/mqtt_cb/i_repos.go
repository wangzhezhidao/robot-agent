package mqtt_cb

type IMqttUpMsgRepo interface {
	//增删改 单查 多查
	Add(obj *UpMsgEn) (num int64, err error)
	Del(id string) (num int64, err error)
	Upd(obj *UpMsgEn, cols ...string) (num int64, err error)
	GetById(id string) (obj *UpMsgEn, has bool, err error)
	Find(parm FindParms) (msgs []UpMsgEn, total int64, err error)
}

type FindParms struct {
}
