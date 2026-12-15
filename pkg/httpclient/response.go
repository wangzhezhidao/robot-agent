package httpclient

import "time"

type CommonResponse[D any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    D      `json:"data"`
}

type ListResponse[T any] struct {
	Data  []T   `json:"data"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
}

type LoginResponse struct {
	Token  string     `json:"token"`
	Tenant TenantResp `json:"tenant"`
	User   UserResp   `json:"user"`
}

type TenantResp struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type UserResp struct {
	ID          uint       `json:"id"`
	DisplayName string     `json:"displayName"`
	Username    string     `json:"username"`
	Status      string     `json:"status"`
	GroupIDs    []int      `json:"groupIDs"`
	Roles       []RoleResp `json:"roles"`
}

const (
	RoleCodeSPAdmin = "super_admin"
	RoleCodeAdmin   = "admin"
	RoleCodeUser    = "user"

	UserStatusActive  = "active"
	UserStatusPending = "pending"

	TaskStatusPending   = "pending"
	TaskStatusActive    = "active"
	TaskStatusCompleted = "completed"
)

type RoleResp struct {
	ID    uint   `json:"id"`
	Name  string `json:"name"`
	Code  string `json:"code"`
	Scope string `json:"scope" `
}

type UploadFileResponse struct {
	UploadId string `json:"upload_id"`
}

type GroupItem struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type ListTasksItem struct {
	ID             uint      `json:"id" `
	Name           string    `json:"name"`
	Description_t  string    `json:"description"`
	CollectorGroup GroupItem `json:"collectorGroup"`
	TaskFileCount  int       `json:"taskFileCount"`

	RedundantFactor float64 `json:"redundantFactor"`
	Quantity        float64 `json:"quantity"`

	CollectStatus string `json:"collectStatus"`
}

type ListEquipInstsItem struct {
	ID            uint   `json:"id"`
	Name          string `json:"name"`
	SN            string `json:"sn"`
	Status        string `json:"status"`
	Description_t string `json:"description"`
}

type TaskFileItem struct {
	ID                       int       `json:"id"`
	CreatedAt                time.Time `json:"createdAt"`
	UpdatedAt                time.Time `json:"updatedAt"`
	TenantID                 int       `json:"tenantID"`
	DeletedAt                any       `json:"deletedAt"`
	CreatorID                int       `json:"creatorID"`
	TaskID                   uint      `json:"taskID"`
	Filename                 string    `json:"filename"`
	EquipmentInstanceID      uint      `json:"equipmentInstanceID"`
	Duration                 int       `json:"duration"`
	Annotated                bool      `json:"annotated"`
	AnnotatorID              int       `json:"annotatorID"`
	Annotator                any       `json:"annotator"`
	AnnotatedAt              any       `json:"annotatedAt"`
	AnnotationFrontEndConfig string    `json:"annotationFrontEndConfig"`
	Reviewed                 bool      `json:"reviewed"`
	ReviewResult             string    `json:"reviewResult"`
	ReviewerID               int       `json:"reviewerID"`
	Reviewer                 any       `json:"reviewer"`
	ReviewedAt               any       `json:"reviewedAt"`
	ReviewComment            string    `json:"reviewComment"`
	Status                   string    `json:"status"`
	Size                     int       `json:"size"`
}

type DataToolCfg struct {
	UploadLimit int    `json:"uploadLimit"` // 上传并发限制
	UploadStart string `json:"uploadStart"` // 上传开始时间
	UploadEnd   string `json:"uploadEnd"`   // 上传结束时间
}

type HealthResp struct {
	Status  string `json:"status"`
	RunType string `json:"runType"`
	Version string `json:"version"`
}
