package login

import (
	"fmt"
	"os/exec"
	"path"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
)

const (
	LoginUserCacheHour = 24 * 60
)

var cacheLoginUser = ttlcache.New[string, *LoginUser]()
var cacheLoginUserKey = ttlcache.New[uint, string]()

func LoginByAKToCache(globalCfg *UserIni, as LoginReq) (loginUser *LoginUser, oldUserAk OldUserAk, err error) {
	if as.AccessKey == "" {
		return nil, oldUserAk, fmt.Errorf("accessKey cannot be empty")
	}
	if as.SecretKey == "" {
		return nil, oldUserAk, fmt.Errorf("secretKey cannot be empty")
	}
	client := httpclient.NewClient(globalCfg.ServerURL, "")
	loginResp, err := client.LoginByAK(as.AccessKey, as.SecretKey)
	if err != nil {
		fmt.Printf("login failed: %v\n", err)
		return nil, oldUserAk, err
	}

	if loginResp.User.Status != httpclient.UserStatusActive {
		fmt.Printf("user status is %s, cannot login\n", loginResp.User.Status)
		return nil, oldUserAk, fmt.Errorf("user status is %s, cannot login", loginResp.User.Status)
	}

	if globalCfg.NeedSamba >= 0 {
		// 执行 创建共享用户脚本 add_samba_u.sh
		output, err := exec.Command("/bin/bash", "add_samba_u.sh", loginResp.User.Username, as.AccessKey, path.Join(globalCfg.DataRootPath, loginResp.User.Username)).Output()
		if err != nil {
			fmt.Printf("add samba user failed: %v\n", err)
			fmt.Printf("add samba user output: %s\n", string(output))
			return nil, oldUserAk, err
		}

		fmt.Println("-----------------------------------")
		fmt.Printf("add samba user output: %s\n", string(output))
		fmt.Println("-----------------------------------")
	}

	loginUser = &LoginUser{
		AK:          as.AccessKey,
		SK:          as.SecretKey,
		Token:       loginResp.Token,
		UserID:      loginResp.User.ID,
		DisplayName: loginResp.User.Username,
		TenantID:    loginResp.Tenant.ID,
		GroupIDs:    loginResp.User.GroupIDs,
		IsAdmin:     false,
	}

	for _, role := range loginResp.User.Roles {
		if role.Code == httpclient.RoleCodeAdmin || role.Code == httpclient.RoleCodeSPAdmin {
			loginUser.IsAdmin = true
			break
		}
	}

	// 清理旧的ak缓存
	if cacheLoginUserKey.Get(loginResp.User.ID) != nil {
		ak := cacheLoginUserKey.Get(loginResp.User.ID).Value()
		if ak != "" && ak != as.AccessKey {
			cacheLoginUser.Delete(ak)
			oldUserAk.UserChanged = true
			oldUserAk.OldAK = ak
		}
	}

	cacheLoginUserKey.Set(loginResp.User.ID, as.AccessKey, time.Hour*LoginUserCacheHour)
	cacheLoginUser.Set(as.AccessKey, loginUser, time.Hour*LoginUserCacheHour)
	fmt.Println(loginResp.User.Username + " login success")
	return loginUser, oldUserAk, nil
}

func CheckAK(accessKey string) (*LoginUser, error) {
	if accessKey == "" {
		return nil, fmt.Errorf("accessKey cannot be empty")
	}
	loginUser := cacheLoginUser.Get(accessKey)
	if loginUser == nil {
		return nil, fmt.Errorf("invalid accessKey")
	}
	return loginUser.Value(), nil
}
