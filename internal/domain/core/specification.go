package core

import "fmt"

type ISpecification interface {
	// 只支持And条件组合
	AddAnd(vy func() error) ISpecification
	// 多个Or条件的组合
	AddOrSps(vys []func() error, errMsg string) ISpecification
	// 链式验证结果
	Verify() (err error)
}

type specification struct {
	spArr []coreSps
}

type coreSps struct {
	vy     func() error
	orVys  []func() error
	errMsg string
}

func NewSp() ISpecification {
	sp := specification{}
	return &sp
}

func (sp *specification) AddAnd(vy func() error) ISpecification {
	sp.spArr = append(sp.spArr, coreSps{vy: vy})
	return sp
}

func (sp *specification) AddOrSps(vys []func() error, errMsg string) ISpecification {
	sp.spArr = append(sp.spArr, coreSps{
		orVys:  vys,
		errMsg: errMsg,
	})
	return sp
}

func (sp *specification) Verify() (err error) {
	defer func() {
		sp.spArr = nil
	}()
	for _, item := range sp.spArr {
		if item.vy != nil {
			err = item.vy()
		}
		if len(item.orVys) > 0 {
			err = fmt.Errorf(item.errMsg)
			for _, f := range item.orVys {
				errIn := f()
				if errIn == nil { // Or 任何一个通过则通过
					err = nil
					break
				}
			}
		}
		if err != nil {
			return
		}
	}
	return
}
