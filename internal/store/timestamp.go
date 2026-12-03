package store

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// Timestamp 是 DATETIME 列的读写适配类型，读取兼容整数毫秒、文本与驱动转换后的时间，写入为 Unix 毫秒整数。
type Timestamp struct {
	Time time.Time
}

// textTimeLayouts 是可识别的文本时间格式，无时区的按 UTC 解释。
var textTimeLayouts = []string{
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999 -0700 MST",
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

// parseText 按 textTimeLayouts 依次解析文本时间。
func (t *Timestamp) parseText(s string) error {
	for _, layout := range textTimeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			t.Time = parsed.UTC()
			return nil
		}
	}
	return fmt.Errorf("store: unrecognized timestamp text %q", s)
}

// Value 实现 driver.Valuer，写出 Unix 毫秒整数。
func (t Timestamp) Value() (driver.Value, error) {
	return t.Time.UnixMilli(), nil
}
