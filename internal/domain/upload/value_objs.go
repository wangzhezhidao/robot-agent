package upload

import "github.com/wangzhezhidao/robot-agent/pkg/httpclient"

type DefaultUpFlags struct {
	CopyFiles bool `json:"copyFiles"`
}

type UserInfo struct {
	AK          string                 `json:"-"`
	UserName    string                 `json:"userName"`
	TaskNum     int                    `json:"taskNum"`
	UploadNum   int                    `json:"uploadNum"`
	DataToolCfg httpclient.DataToolCfg `json:"dataToolCfg"`
	AllFilesNum int                    `json:"allFilesNum"`
	AllSize     string                 `json:"allSize"`
	StatusMap   map[string]int         `json:"statusMap"`
	TaskList    []TaskUpInfo           `json:"taskList"`
}

type TaskUpInfo struct {
	TaskId   uint   `json:"taskId"`
	TaskName string `json:"taskName"`

	TaskLocalDir    string         `json:"taskLocalDir"`
	TotalLocalFiles int            `json:"totalLocalFiles"`
	TotalLocalSize  string         `json:"totalLocalSize"`
	StatusMap       map[string]int `json:"statusMap"`
}
type DashboardResp struct {
	UpUserNum    int        `json:"upUserNum"`
	UserInfoList []UserInfo `json:"userInfoList"`
}

type TaskFileCopyCfg struct {
	ID              uint   `json:"id"`              // 设备实例ID
	Name            string `json:"name"`            // 设备实例名称
	SN              string `json:"sn"`              // 设备实例SN
	Status          string `json:"status"`          // 状态
	Description_t   string `json:"description"`     // 描述
	FileSourcePath  string `json:"fileSourcePath"`  // 文件源路径
	IsDelSourceFile bool   `json:"isDelSourceFile"` // 是否删除源文件
	FileRegex       string `json:"fileRegex"`       // 文件匹配正则
}
