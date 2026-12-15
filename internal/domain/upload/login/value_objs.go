package login

type LoginReq struct {
	AccessKey string `json:"accessKey" from:"accessKey" validate:"required"`
	SecretKey string `json:"secretKey" from:"secretKey" validate:"required"`
}

type LoginResp struct {
	AccessKey   string `json:"accessKey"`
	IsAdmin     bool   `json:"isAdmin"`
	UserID      uint   `json:"userId"`
	DisplayName string `json:"displayName"`
}

type LoginUser struct {
	AK          string `json:"ak"`
	SK          string `json:"sk"`
	Token       string `json:"token"`
	UserID      uint   `json:"user_id"`
	DisplayName string `json:"displayName"`
	TenantID    uint   `json:"tenant_id"`
	IsAdmin     bool   `json:"is_admin"`
	GroupIDs    []int  `json:"groupIDs"`
}

type OldUserAk struct {
	OldAK       string `json:"ak"`
	UserChanged bool
}

type UserIni struct {
	AK           string `ini:"ak" json:"ak"`
	SK           string `ini:"sk" json:"sk"`
	ServerURL    string `ini:"server_url" json:"serverURL"`
	Scan         int    `ini:"scan" json:"scan"`
	UploadLimit  int    `ini:"upload_limit" json:"uploadLimit"`
	UploadStart  string `ini:"upload_start" json:"uploadStart"`
	UploadEnd    string `ini:"upload_end" json:"uploadEnd"`
	DataRootPath string `ini:"data_root_path" json:"dataRootPath"`
	NeedSamba    int    `ini:"need_samba" json:"needSamba"`
	InitMQTT     int    `ini:"init_mqtt" json:"initMQTT"`
	MQTTBroker   string `ini:"mqtt_broker" json:"mqttBroker"`
	MQTTClientID string `ini:"mqtt_client_id" json:"mqttClientID"`
	MQTTTopic    string `ini:"mqtt_topic" json:"mqttTopic"`
}
