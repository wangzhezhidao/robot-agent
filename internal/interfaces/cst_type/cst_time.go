package cst_type

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ZoerTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.Local)
var ZoerPaaSTime = PaaSTime(ZoerTime)

type TimeStamp int64

func (ts TimeStamp) MarshalJSON() ([]byte, error) {
	if ts <= 0 {
		return []byte("\"\""), nil
	}
	t := time.Unix(int64(ts), 0)
	if y := t.Year(); y < 0 || y >= 10000 {
		// RFC 3339 is clear that years are 4 digits exactly.
		// See golang.org/issue/4556#c15 for more discussion.
		return nil, errors.New("Time.MarshalJSON: year outside of range [0,9999]")
	}

	b := make([]byte, 0, len(time.RFC3339Nano)+2)
	b = append(b, '"')
	b = t.AppendFormat(b, time.RFC3339Nano)
	b = append(b, '"')
	return b, nil
}

func (ts *TimeStamp) UnmarshalJSON(data []byte) error {
	// Ignore null, like in the main JSON package.
	if string(data) == "null" || string(data) == "\"\"" {
		return nil
	}
	// Fractional seconds are handled implicitly by Parse.
	var err error
	parseTime, err := time.Parse(`"`+time.RFC3339+`"`, string(data))
	if err != nil {
		return err
	}
	*ts = TimeStamp(parseTime.Unix())
	return err
}

// 该自定义的时间类型，Marshal 成 json 是，如果 IsZero Marshal 结果是空字符串
// json 格式为
type PaaSTime time.Time

func (ts PaaSTime) Format(layout string) string {
	return time.Time(ts).Format(layout)
}

func (ts PaaSTime) IsZero() bool {
	return time.Time(ts).IsZero()
}

func (ts PaaSTime) MarshalJSON() ([]byte, error) {
	t := time.Time(ts)
	if t.IsZero() || t == ZoerTime {
		return []byte("\"\""), nil
	}

	b := make([]byte, 0, len(time.RFC3339)+2)
	b = append(b, '"')
	b = t.AppendFormat(b, time.RFC3339)
	b = append(b, '"')
	return b, nil
}

func (ts *PaaSTime) UnmarshalJSON(data []byte) error {
	if string(data) == "null" || string(data) == "\"\"" {
		*ts = ZoerPaaSTime
		return nil
	}
	strData := strings.Trim(string(data), "\"")
	parseTime, err := time.Parse(time.RFC3339, strData)
	if err != nil {
		return err
	}
	*ts = PaaSTime(parseTime)
	return err
}

func (ts *PaaSTime) Sub(st PaaSTime) time.Duration {
	return time.Time(*ts).Sub(time.Time(st))
}

func (j *PaaSTime) Scan(value interface{}) error {
	tt, ok := value.(time.Time)
	if !ok {
		return errors.New(fmt.Sprint("Failed to unmarshal PaaSTime value:", value))
	}
	*j = PaaSTime(tt)
	return nil
}

func (j PaaSTime) Value() (driver.Value, error) {
	return time.Time(j), nil
}
