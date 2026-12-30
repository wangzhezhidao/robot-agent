package upload

import (
	"fmt"

	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/login"
)

func (a *uploadAggregate) Login(loginReq login.LoginReq) (resp login.LoginResp, err error) {
	flags, err := parseCfg()
	if err != nil {
		return
	}

	loginUser, oldUser, err := login.LoginByAKToCache(&flags, loginReq)
	if err != nil {
		err = fmt.Errorf("login.LoginByAKToCache failed: %w", err)
		return
	}

	if oldUser.UserChanged || oldUser.OldAK != "" && oldUser.OldAK != loginReq.AccessKey {
		collector.RemoveCollectorSvc(oldUser.OldAK)
	}
	resp = login.LoginResp{
		AccessKey:   loginReq.AccessKey,
		IsAdmin:     loginUser.IsAdmin,
		UserID:      loginUser.UserID,
		DisplayName: loginUser.DisplayName,
	}

	return
}

func (a *uploadAggregate) CheckAK(ak string) (*login.LoginUser, error) {
	return login.CheckAK(ak)
}
