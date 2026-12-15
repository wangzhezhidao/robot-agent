package httpclient

type CmnReq struct {
	Page             int    `json:"page"`
	Size             int    `json:"size"`
	Keywords         string `json:"keywords"`
	CollectorGroupID uint   `json:"collectorGroupID"`
}

type TaskListReq struct {
	CmnReq
	CollectorID uint `json:"collectorID"`
}

type EquipInsReq struct {
	CmnReq
	TaskID uint `json:"taskID"`
	UserID uint `json:"userID"`
}

type TaskFilesReq struct {
	CmnReq
	TaskID uint `json:"taskID"`
}
