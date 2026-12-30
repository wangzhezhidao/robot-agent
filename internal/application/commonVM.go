package application

import "net/http"

// 应用层的struct ,主要是为了适配表现层的数据格式。正常情况下，领域模型是无法直接暴露给用户直接使用的。

type Page struct {
	PageSize int `form:"pageSize" json:"pageSize"` //单页数量, 如果给 0 表示查全部数据[有些接口禁止获取全部]
	PageNum  int `form:"pageNum" json:"pageNum"`   //页码数,从1开始
}

type Response struct {
	Success   bool        `json:"success" binding:"required"`
	ErrorCode int         `json:"errorCode" binding:"required"`
	ErrorMsg  string      `json:"errorMsg" binding:"required"`
	Data      interface{} `json:"data" swaggertype:"object" ` // Sagger排版问题，data 字段会跟Response平级了，使用时请注意下
}

func GenOkResp(data interface{}) (rst *Response) {
	return &Response{
		Success:   true,
		ErrorCode: http.StatusOK,
		ErrorMsg:  "",
		Data:      data,
	}
}
