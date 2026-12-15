package collector

import (
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
)

type UpCfg struct {
	UserQuery
	CfgToken     string `ini:"token" json:"token"`
	ServerURL    string `ini:"server_url" json:"serverURL"`
	DataRootPath string `ini:"data_root_path" json:"dataRootPath"`

	LoginUser login.LoginUser
}

type UserQuery struct {
	UserAK        string `ini:"user_ak" json:"userAK"`
	QueryType     string `ini:"query_type" json:"queryType"`
	NeedDuplicate bool   `ini:"need_duplicate" json:"needDuplicate"`
}
