package store

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
)

// Timestamp 是 DATETIME 列的读写适配类型，读取兼容整数毫秒、文本与驱动转换后的时间，写入为 Unix 毫秒整数。
type Timestamp struct {
	Time time.Time
}

// goStringLayout 是 Go time.Time.String 输出的时间格式。
const goStringLayout = "2006-01-02 15:04:05.999999999 -0700 MST"

// driverTimeLayouts 是 modernc.org/sqlite 把 DATETIME 列文本转成 time.Time 时依次尝试的格式。
var driverTimeLayouts = []string{
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02T15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	"2006-01-02",
}

// textTimeLayouts 是驱动未能转换时继续尝试的文本时间格式，无时区的按 UTC 解释。
var textTimeLayouts = []string{
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	goStringLayout,
}

// Scan 实现 sql.Scanner。
func (t *Timestamp) Scan(src any) error {
	switch v := src.(type) {
	case int64:
		t.Time = time.UnixMilli(v).UTC()
		return nil
	case time.Time:
		t.Time = v.UTC()
		return nil
	case string:
		return t.parseText(v)
	case []byte:
		return t.parseText(string(v))
	default:
		return fmt.Errorf("store: cannot scan %T into Timestamp", src)
	}
}

// parseText 用 parseTimestampText 解析文本时间。
func (t *Timestamp) parseText(s string) error {
	parsed, err := parseTimestampText(s)
	if err != nil {
		return err
	}
	t.Time = parsed
	return nil
}

// parseTimestampText 是读取与排序共用的文本时间解析器，先按驱动的转换规则、再按 textTimeLayouts 解析，结果为 UTC。
func parseTimestampText(s string) (time.Time, error) {
	if parsed, ok := parseDriverTimeText(s); ok {
		return parsed.UTC(), nil
	}
	for _, layout := range textTimeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("store: unrecognized timestamp text %q", s)
}

// parseDriverTimeText 复现 modernc.org/sqlite 在未设置 _loc 时把 DATETIME 列文本转成 time.Time 的规则。
func parseDriverTimeText(s string) (time.Time, bool) {
	goString := s
	if i := strings.Index(s, "m="); i > 0 {
		goString = s[:i]
	}
	if parsed, err := time.Parse(goStringLayout, strings.TrimSpace(goString)); err == nil {
		return parsed, true
	}
	trimmed, _ := strings.CutSuffix(s, "Z")
	for _, layout := range driverTimeLayouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// Value 实现 driver.Valuer，写出 Unix 毫秒整数。
func (t Timestamp) Value() (driver.Value, error) {
	return t.Time.UnixMilli(), nil
}
