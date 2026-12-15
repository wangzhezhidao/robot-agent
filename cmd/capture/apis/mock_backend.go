package apis

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wangzhezhidao/robot-agent/pkg/httpclient"
	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/http/response"
)

// mock_backend 用内置数据模拟采集后台，实现 pkg/httpclient.Client 依赖的 5 个接口，
// 让 agent 端不依赖外部服务也能完整跑通 登录 -> 拉任务 -> 扫描文件 -> 分片上传 -> 查重。
//
//	POST /api/v1/iam/auth/ak-login                    AK/SK 登录
//	GET  /api/v1/data/task                            采集任务列表
//	GET  /api/v1/equipment/instance                   设备实例列表
//	POST /api/v1/data/task/{taskId}/task-file/upload  分片上传（action=start / action=upload）
//	GET  /api/v1/data/task/{taskId}/task-file         任务下已上传的文件列表
//
// 后台的返回体是 {"code":0,"message":"","data":...} 且 HTTP 状态码必须是 200，
// 所以这里统一用 response.Raw 跳过 gofr 默认的 {"data":..,"error":..} 包装，
// 再由 mockStatusMd 把 gofr 给 POST 自动写的 201 改回 200。
// 上传结果落盘到 <data>/mock/backend.json，重启后仍能演示“文件已存在”的查重逻辑。

const (
	mockFilePageSize   = 30000
	mockStateFileName  = "backend.json"
	mockDefaultUserID  = 1001
	mockDefaultGroupID = 7
)

// mockEnvelope 后台统一响应体。
type mockEnvelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// mockList 后台统一列表体。
type mockList struct {
	Data  any   `json:"data"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
}

type mockUser struct {
	ID          uint   `json:"id"`
	DisplayName string `json:"displayName"`
	Username    string `json:"username"`
	AK          string `json:"ak"`
	Admin       bool   `json:"admin"`
}

type mockTask struct {
	ID              uint    `json:"id"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	GroupID         uint    `json:"groupId"`
	GroupName       string  `json:"groupName"`
	RedundantFactor float64 `json:"redundantFactor"`
	Quantity        float64 `json:"quantity"`
	CollectStatus   string  `json:"collectStatus"`
}

type mockEquip struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	SN          string `json:"sn"`
	Status      string `json:"status"`
	Description string `json:"description"`
}

// mockUpload 一次进行中的分片上传。
type mockUpload struct {
	ID        string       `json:"id"`
	TaskID    uint         `json:"taskId"`
	EquipID   uint         `json:"equipId"`
	Filename  string       `json:"filename"`
	PartCount int          `json:"partCount"`
	Parts     map[int]bool `json:"parts"`
	Bytes     int64        `json:"bytes"`
	StartedAt time.Time    `json:"startedAt"`
}

type mockState struct {
	Files []*httpclient.TaskFileItem `json:"files"`
}

type mockServer struct {
	mu      sync.Mutex
	dir     string
	user    mockUser
	tasks   []*mockTask
	equips  []*mockEquip
	files   []*httpclient.TaskFileItem
	uploads map[string]*mockUpload
	nextID  int
	seq     int64
}

// newMockServer 构造 mock 后台，并加载上次落盘的上传记录。
func newMockServer(dataDir string) *mockServer {
	m := &mockServer{
		dir:     filepath.Join(dataDir, "mock"),
		uploads: make(map[string]*mockUpload),
		nextID:  1,
	}
	m.seed()
	m.load()

	return m
}

// seed 生成一份最小可用的后台数据，用户与采集组可用 MOCK_* 环境变量覆盖。
func (m *mockServer) seed() {
	userID := uint(mockEnvInt("MOCK_USER_ID", mockDefaultUserID))
	groupID := uint(mockEnvInt("MOCK_GROUP_ID", mockDefaultGroupID))

	m.user = mockUser{ID: userID, DisplayName: "演示采集员", Username: "mock_collector"}
	m.equips = []*mockEquip{
		{ID: 1, Name: "ALOHA-演示双臂", SN: "SN-ALOHA-0001", Status: "online", Description: "mock 设备实例"},
		{ID: 2, Name: "ALOHA-实例B", SN: "SN-ALOHA-0002", Status: "offline", Description: "mock 设备实例"},
	}
	m.tasks = []*mockTask{
		{ID: 1, Name: "桌面抓取-数据采集", Description: "mock 任务，采集进行中", GroupID: groupID,
			GroupName: "演示采集组", RedundantFactor: 1, Quantity: 20, CollectStatus: httpclient.TaskStatusActive},
		{ID: 2, Name: "叠衣服-待采集", Description: "mock 任务，尚未开始", GroupID: groupID,
			GroupName: "演示采集组", RedundantFactor: 1.2, Quantity: 50, CollectStatus: httpclient.TaskStatusPending},
		{ID: 3, Name: "倒水-已完成", Description: "mock 任务，已结束，agent 会跳过", GroupID: groupID,
			GroupName: "演示采集组", RedundantFactor: 1, Quantity: 10, CollectStatus: httpclient.TaskStatusCompleted},
	}
}

func (m *mockServer) path() string {
	return filepath.Join(m.dir, mockStateFileName)
}

func (m *mockServer) load() {
	b, err := os.ReadFile(m.path())
	if err != nil {
		return
	}

	st := mockState{}
	if err := json.Unmarshal(b, &st); err != nil {
		return
	}

	m.files = st.Files
	for _, f := range m.files {
		if f.ID >= m.nextID {
			m.nextID = f.ID + 1
		}
	}
}

// save 落盘上传记录，调用方需持有 m.mu。
func (m *mockServer) save() {
	if err := os.MkdirAll(m.dir, os.ModePerm); err != nil {
		return
	}

	b, err := json.MarshalIndent(mockState{Files: m.files}, "", "  ")
	if err != nil {
		return
	}

	tmp := m.path() + ".tmp"
	if err := os.WriteFile(tmp, b, os.ModePerm); err != nil {
		return
	}
	_ = os.Rename(tmp, m.path())
}

// ---- handlers ----

// akLogin 对应 httpclient.Client.LoginByAK。演示用途，任意 AK 都放行并归到同一个用户。
func (m *mockServer) akLogin(c *gofr.Context) (any, error) {
	var req struct {
		AccessKeyID string `json:"accessKeyID"`
		SecretKey   string `json:"secretKey"`
	}
	_ = c.Bind(&req)

	if strings.TrimSpace(req.AccessKeyID) == "" {
		return mockError(http.StatusBadRequest, "accessKeyID is required"), nil
	}

	m.mu.Lock()
	m.user.AK = req.AccessKeyID
	user := m.user
	m.mu.Unlock()

	resp := httpclient.LoginResponse{
		Token:  fmt.Sprintf("mock-token-%d-%d", user.ID, time.Now().Unix()),
		Tenant: httpclient.TenantResp{ID: 1, Name: "演示租户", Code: "mock"},
		User: httpclient.UserResp{
			ID:          user.ID,
			DisplayName: user.DisplayName,
			Username:    user.Username,
			Status:      httpclient.UserStatusActive,
			GroupIDs:    []int{int(mockEnvInt("MOCK_GROUP_ID", mockDefaultGroupID))},
			Roles: []httpclient.RoleResp{{
				ID: 3, Name: "采集员", Code: httpclient.RoleCodeUser, Scope: httpclient.RoleCodeUser,
			}},
		},
	}

	return mockOK(resp), nil
}

// listTasks 对应 httpclient.Client.ListTasks。
func (m *mockServer) listTasks(c *gofr.Context) (any, error) {
	page, size := mockPage(c)
	kw := strings.ToLower(strings.TrimSpace(c.Param("keywords")))

	m.mu.Lock()
	items := make([]*httpclient.ListTasksItem, 0, len(m.tasks))
	for _, t := range m.tasks {
		if kw != "" && !strings.Contains(strings.ToLower(t.Name), kw) {
			continue
		}

		items = append(items, &httpclient.ListTasksItem{
			ID:              t.ID,
			Name:            t.Name,
			Description_t:   t.Description,
			CollectorGroup:  httpclient.GroupItem{ID: t.GroupID, Name: t.GroupName},
			TaskFileCount:   m.countFiles(t.ID),
			RedundantFactor: t.RedundantFactor,
			Quantity:        t.Quantity,
			CollectStatus:   t.CollectStatus,
		})
	}
	m.mu.Unlock()

	return mockOK(mockList{Data: mockPaging(items, page, size), Total: int64(len(items)), Page: page, Limit: size}), nil
}

// listEquipInsts 对应 httpclient.Client.ListEquipInsts。
func (m *mockServer) listEquipInsts(c *gofr.Context) (any, error) {
	page, size := mockPage(c)
	kw := strings.ToLower(strings.TrimSpace(c.Param("keywords")))

	m.mu.Lock()
	items := make([]*httpclient.ListEquipInstsItem, 0, len(m.equips))
	for _, e := range m.equips {
		if kw != "" && !strings.Contains(strings.ToLower(e.Name), kw) && !strings.Contains(strings.ToLower(e.SN), kw) {
			continue
		}

		items = append(items, &httpclient.ListEquipInstsItem{
			ID:            e.ID,
			Name:          e.Name,
			SN:            e.SN,
			Status:        e.Status,
			Description_t: e.Description,
		})
	}
	m.mu.Unlock()

	return mockOK(mockList{Data: mockPaging(items, page, size), Total: int64(len(items)), Page: page, Limit: size}), nil
}

// listTaskFiles 对应 httpclient.Client.ListTaskFiles，agent 用它判断本地文件是否已上传过。
func (m *mockServer) listTaskFiles(c *gofr.Context) (any, error) {
	page, size := mockPage(c)
	taskID := mockPathUint(c, "taskId")

	m.mu.Lock()
	items := make([]*httpclient.TaskFileItem, 0, len(m.files))
	for _, f := range m.files {
		if f.TaskID == taskID {
			items = append(items, f)
		}
	}
	m.mu.Unlock()

	return mockOK(mockList{Data: mockPaging(items, page, size), Total: int64(len(items)), Page: page, Limit: size}), nil
}

// uploadTaskFile 对应 httpclient.Client.PushTaskFileV3。
// start 和每一个分片都必须是 HTTP 200，否则 agent 直接判定上传失败。
func (m *mockServer) uploadTaskFile(c *gofr.Context) (any, error) {
	taskID := mockPathUint(c, "taskId")
	filename := c.Param("filename")
	equipID := mockParamUint(c, "equipmentInstanceID")
	action := strings.ToLower(strings.TrimSpace(c.Param("action")))

	if filename == "" {
		return mockError(http.StatusBadRequest, "filename is required"), nil
	}

	switch action {
	case "start":
		m.mu.Lock()
		m.seq++
		up := &mockUpload{
			ID:        fmt.Sprintf("mock-upload-%d-%d-%d", taskID, equipID, m.seq),
			TaskID:    taskID,
			EquipID:   equipID,
			Filename:  filename,
			Parts:     make(map[int]bool),
			StartedAt: time.Now(),
		}
		m.uploads[up.ID] = up
		m.mu.Unlock()

		return mockOK(httpclient.UploadFileResponse{UploadId: up.ID}), nil

	case "upload":
		uploadID := c.Param("uploadId")
		partNumber := mockParamInt(c, "partNumber")
		partCount := mockParamInt(c, "partCount")

		m.mu.Lock()
		up, ok := m.uploads[uploadID]
		if !ok {
			// 允许没有 start 的直接传分片，保证演示不会因为调用顺序而失败。
			up = &mockUpload{ID: uploadID, TaskID: taskID, EquipID: equipID, Filename: filename,
				Parts: make(map[int]bool), StartedAt: time.Now()}
			m.uploads[uploadID] = up
		}
		if partCount > 0 {
			up.PartCount = partCount
		}
		up.Parts[partNumber] = true
		up.Bytes += mockDrainBody(c)

		// 分片按 3MiB 顺序发送，最后一个分片到达即视为上传完成。
		done := up.PartCount > 0 && len(up.Parts) >= up.PartCount
		if done {
			m.registerFile(up)
			delete(m.uploads, uploadID)
			m.save()
		}
		m.mu.Unlock()

		return mockOK(map[string]any{"partNumber": partNumber, "completed": done}), nil

	default:
		return mockError(http.StatusBadRequest, "unsupported action "+strconv.Quote(action)), nil
	}
}

// registerFile 把一次完成的上传登记成任务文件，调用方需持有 m.mu。
func (m *mockServer) registerFile(up *mockUpload) {
	for _, f := range m.files {
		if f.TaskID == up.TaskID && f.EquipmentInstanceID == up.EquipID && f.Filename == up.Filename {
			f.UpdatedAt = time.Now()

			return
		}
	}

	m.files = append(m.files, &httpclient.TaskFileItem{
		ID:                  m.nextID,
		CreatedAt:           up.StartedAt,
		UpdatedAt:           time.Now(),
		TenantID:            1,
		CreatorID:           int(m.user.ID),
		TaskID:              up.TaskID,
		Filename:            up.Filename,
		EquipmentInstanceID: up.EquipID,
		Duration:            int(time.Since(up.StartedAt).Seconds()),
		Status:              "uploaded",
		Size:                int(up.Bytes),
	})
	m.nextID++
}

// countFiles 统计任务下已上传的文件数，调用方需持有 m.mu。
func (m *mockServer) countFiles(taskID uint) int {
	n := 0
	for _, f := range m.files {
		if f.TaskID == taskID {
			n++
		}
	}

	return n
}

// ---- 注册 ----

// registerMockRoutes 把 mock 后台挂到 gofr 上，路由经 tourianMiddleware 直接透传给 gofr。
func registerMockRoutes(app *gofr.App, dataDir string) *mockServer {
	m := newMockServer(dataDir)

	app.UseMiddleware(mockStatusMd)
	app.POST("/api/v1/iam/auth/ak-login", m.akLogin)
	app.GET("/api/v1/data/task", m.listTasks)
	app.GET("/api/v1/equipment/instance", m.listEquipInsts)
	app.POST("/api/v1/data/task/{taskId}/task-file/upload", m.uploadTaskFile)
	app.GET("/api/v1/data/task/{taskId}/task-file", m.listTaskFiles)

	return m
}

// mockStatusMd gofr 对带返回值的 POST 固定写 201，而 httpclient 只接受 200，这里改回来。
// 只作用于 mock 后台的路径，机器人接口保持原状。
func mockStatusMd(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost ||
			!(strings.HasPrefix(r.URL.Path, "/api/v1/data/") || r.URL.Path == "/api/v1/iam/auth/ak-login") {
			next.ServeHTTP(w, r)

			return
		}

		if mockIsUploadPath(r.URL.Path) && r.Body != nil {
			cr := &mockCountReader{ReadCloser: r.Body}
			r.Body = cr
			r = r.WithContext(context.WithValue(r.Context(), mockBodyCountKey{}, cr))
		}

		next.ServeHTTP(&mockStatusWriter{ResponseWriter: w, from: http.StatusCreated, to: http.StatusOK}, r)
	})
}

type mockStatusWriter struct {
	http.ResponseWriter
	status int
	from   int
	to     int
}

func (w *mockStatusWriter) WriteHeader(code int) {
	if code == w.from {
		code = w.to
	}

	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *mockStatusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(b)
}

// ---- helpers ----

func mockOK(data any) response.Raw {
	return response.Raw{Data: mockEnvelope{Code: 0, Message: "", Data: data}}
}

func mockError(code int, message string) response.Raw {
	return response.Raw{Data: mockEnvelope{Code: code, Message: message}}
}

func mockEnvInt(key string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && v > 0 {
		return v
	}

	return def
}

func mockPage(c *gofr.Context) (page, size int) {
	page = mockParamInt(c, "page")
	size = mockParamInt(c, "size")

	if page <= 0 {
		page = 1
	}

	if size <= 0 || size > mockFilePageSize {
		size = mockFilePageSize
	}

	return page, size
}

func mockParamInt(c *gofr.Context, key string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(c.Param(key)))

	return v
}

// mockPathUint 读取路径参数。c.Param 只查 query，路由里的 {taskId} 必须用 PathParam。
func mockPathUint(c *gofr.Context, key string) uint {
	v, _ := strconv.ParseUint(strings.TrimSpace(c.PathParam(key)), 10, 64)

	return uint(v)
}

// mockBodyCountKey 由 mockStatusMd 写入请求上下文，指向统计字节数的 body 包装器。
type mockBodyCountKey struct{}

// mockIsUploadPath 分片上传接口，请求体是二进制，需要单独统计字节数。
func mockIsUploadPath(p string) bool {
	return strings.HasPrefix(p, "/api/v1/data/") && strings.HasSuffix(p, "/task-file/upload")
}

// mockCountReader 包装请求体并累计读到的字节数。agent 发分片时不带 Content-Type，
// gofr 不会解析请求体，所以只能自己排空才能知道大小。
type mockCountReader struct {
	io.ReadCloser
	n int64
}

func (r *mockCountReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	r.n += int64(n)

	return n, err
}

// mockDrainBody 排空当前请求体并返回它的字节数，非上传请求返回 0。
func mockDrainBody(c *gofr.Context) int64 {
	cr, ok := c.Value(mockBodyCountKey{}).(*mockCountReader)
	if !ok || cr == nil {
		return 0
	}
	_, _ = io.Copy(io.Discard, cr)

	return cr.n
}

func mockParamUint(c *gofr.Context, key string) uint {
	v, _ := strconv.ParseUint(strings.TrimSpace(c.Param(key)), 10, 64)

	return uint(v)
}

// mockPaging 按分页截取列表，越界返回空切片而不是 nil，避免 data 为 null。
func mockPaging[T any](items []T, page, size int) []T {
	start := (page - 1) * size
	if start > len(items) {
		start = len(items)
	}

	end := start + size
	if end > len(items) {
		end = len(items)
	}

	return items[start:end]
}

// describe 输出当前 mock 数据概览，用于启动日志。
func (m *mockServer) describe() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	names := make([]string, 0, len(m.tasks))
	for _, t := range m.tasks {
		names = append(names, fmt.Sprintf("%d:%s(%s)", t.ID, t.Name, t.CollectStatus))
	}

	return fmt.Sprintf("users=%d equips=%d tasks=%s uploadedFiles=%d state=%s",
		1, len(m.equips), strings.Join(names, ","), len(m.files), m.path())
}
