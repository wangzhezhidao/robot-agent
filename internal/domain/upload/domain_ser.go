package upload

import (
	"fmt"
	"strconv"

	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/cfg"
)

func parseCfg() (flags login.UserIni, err error) {
	if cfg.Get("SERVER_URL") == "" {
		err = fmt.Errorf("SERVER_URL is empty")
		return
	}
	flags.ServerURL = cfg.Get("SERVER_URL")

	flags.Scan, err = strconv.Atoi(cfg.GetOrDefault("SCAN", "3"))
	if err != nil {
		err = fmt.Errorf("SCAN is not a number: %w", err)
		return
	}
	if flags.Scan == 0 {
		err = fmt.Errorf("SCAN is 0")
		return
	}

	flags.UploadLimit, err = strconv.Atoi(cfg.GetOrDefault("UPLOAD_LIMIT", "100"))
	if err != nil {
		err = fmt.Errorf("UPLOAD_LIMIT is not a number: %w", err)
		return
	}
	if flags.UploadLimit == 0 {
		err = fmt.Errorf("UPLOAD_LIMIT is 0")
		return
	}

	flags.UploadStart = cfg.Get("UPLOAD_START")
	flags.UploadEnd = cfg.Get("UPLOAD_END")
	flags.AK = cfg.Get("AK")
	flags.SK = cfg.Get("SK")
	flags.DataRootPath = cfg.GetOrDefault("DATA_ROOT_PATH", "./data")
	flags.NeedSamba, _ = strconv.Atoi(cfg.GetOrDefault("NEED_SAMBA", "-1"))

	return
}

func userIni2UpCfg(userIni login.UserIni, loginUser login.LoginUser) (upcfg *collector.UpCfg) {
	upcfg = &collector.UpCfg{
		LoginUser:    loginUser,
		CfgToken:     loginUser.Token,
		ServerURL:    userIni.ServerURL,
		DataRootPath: userIni.DataRootPath,
	}
	return upcfg
}
