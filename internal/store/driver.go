package store

import (
	"database/sql/driver"
	"fmt"
	"sync"

	"modernc.org/sqlite"
)

// instantFunction 是把 createdAt 存储值换算成 Unix 毫秒的 SQL 函数名。
const instantFunction = "webtotp_instant"

// registerFunctions 向驱动注册存储层使用的 SQL 函数，每进程只执行一次并缓存结果。
var registerFunctions = sync.OnceValue(func() error {
	if err := sqlite.RegisterDeterministicScalarFunction(instantFunction, 1, instantMillis); err != nil {
		return fmt.Errorf("register SQL function %s: %w", instantFunction, err)
	}
	return nil
})

// instantMillis 实现 webtotp_instant：整数与实数按 Unix 毫秒原样返回，文本按 parseTimestampText 换算，无法解析或为 NULL 时返回 NULL。
func instantMillis(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	switch v := args[0].(type) {
	case int64:
		return v, nil
	case float64:
		return v, nil
	case string:
		return textInstantMillis(v), nil
	case []byte:
		return textInstantMillis(string(v)), nil
	default:
		return nil, nil
	}
}

// textInstantMillis 把文本时间换算成 Unix 毫秒，无法解析时返回 nil。
func textInstantMillis(s string) driver.Value {
	parsed, err := parseTimestampText(s)
	if err != nil {
		return nil
	}
	return parsed.UnixMilli()
}

// orderByInstant 返回按 alias 表 createdAt 的时间点从新到旧、并列时按 rowid 的 rowidDirection 方向排序的 ORDER BY 子句。
func orderByInstant(alias, rowidDirection string) string {
	return ` ORDER BY ` + instantFunction + `(` + alias + `."createdAt") DESC, ` + alias + `.rowid ` + rowidDirection
}
