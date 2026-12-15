package core

type RespResult struct {
	ErrorCode int         `json:"errorCode"`
	ErrorMsg  string      `json:"errorMsg"`
	Success   bool        `json:"success"`
	Data      interface{} `json:"data"`
}
