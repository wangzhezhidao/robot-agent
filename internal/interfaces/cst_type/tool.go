package cst_type

import "time"

func ParseTime(str string) (t PaaSTime, err error) {
	if str == "" {
		t = ZoerPaaSTime
		return
	}
	goTime, err := time.ParseInLocation("15:04", str, time.Local)
	if err != nil {
		return
	}
	// 为了解决入库时 mysql 报年份不在 [1, 9999] 范围内
	goTime = goTime.AddDate(1970, 0, 0)
	t = PaaSTime(goTime)
	return
}

func FormatTime(t PaaSTime) (str string) {
	goTime := time.Time(t)
	if goTime.IsZero() || goTime.Equal(time.Time(ZoerPaaSTime)) {
		return
	}
	str = goTime.Local().Format("15:04")
	return
}
