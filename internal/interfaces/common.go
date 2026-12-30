package interfaces

const (
	ConstAllStatus = -1 //
)

type Pages struct {
	NeedAll   bool `form:"-" json:"-"`             // 特殊处理，需要所有数据
	OnlyCount bool `form:"-" json:"-"`             // 只需要数量，不需要数据
	PageNum   int  `form:"pageNum" json:"pageNum"` // 页数，从 1 开始
	// 默认必须控制返回数据的数量禁止大于100，禁止全量返回所有数据。如果需要返回所有基础数据等，额外写接口。
	PageSize int `form:"pageSize" json:"pageSize"`
}
