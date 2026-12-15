package application

import (
	"time"

	"github.com/wangzhezhidao/robot-agent/internal/domain/upload"
	"github.com/wangzhezhidao/robot-agent/internal/domain/upload/collector"
)

type FindUserTasksVM struct {
	collector.UserQuery
}

type TaskFileCopyCfgVM struct {
	upload.TaskFileCopyCfg
}

type DefaultUpFlagsVM struct {
	upload.DefaultUpFlags
}

// EventFileCopyLog WS 下行消息中文件复制进度日志的事件名。
const EventFileCopyLog = "fileCopyLog"

// FileCopyLogVM 推送给 WS 长连接的一条文件复制进度日志。
type FileCopyLogVM struct {
	Event string `json:"event"`
	Data  string `json:"data"`
	TS    string `json:"ts"`
}

// NewFileCopyLogVM 把领域层的一条复制日志包装成下行事件。
func NewFileCopyLogVM(msg string) FileCopyLogVM {
	return FileCopyLogVM{
		Event: EventFileCopyLog,
		Data:  msg,
		TS:    time.Now().Format(time.RFC3339Nano),
	}
}
