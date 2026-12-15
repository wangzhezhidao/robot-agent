package utils

import "gofr.dev/pkg/gofr/http/response"

type CommonResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type ListResponse struct {
	Data  any   `json:"data"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
}

type HealthResp struct {
	Status  string `json:"status"`
	RunType string `json:"runType"`
	Version string `json:"version"`
}

// HandleOkWithData 原样返回业务结构体。
// gofr 默认会把 handler 的返回值再包一层 {"data":...,"error":null}，
// 用 response.Raw 可以跳过这层包装，让前端直接拿到 code/message/data。
func HandleOkWithData(resp any) (any, error) {
	return response.Raw{Data: resp}, nil
}

// HandleOk 成功返回
func HandleOk() (any, error) {
	return HandleOkWithData(&CommonResponse{
		Code:    0,
		Message: "",
	})
}
