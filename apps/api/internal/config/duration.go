package config

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxDurationInputLength 是时长字符串允许的最大长度，超出即视为非法，与 ms 库一致。
const maxDurationInputLength = 100

// durationPattern 匹配 ms 库接受的“数值 + 可选空格 + 可选单位”形式。
var durationPattern = regexp.MustCompile(`^(-?[0-9]*\.?[0-9]+) *([A-Za-z]+)?$`)

// durationUnitMillis 把 ms 库支持的每种单位写法（小写）映射为对应的毫秒数。
var durationUnitMillis = map[string]float64{
	"milliseconds": 1,
	"millisecond":  1,
	"msecs":        1,
	"msec":         1,
	"ms":           1,
	"seconds":      1000,
	"second":       1000,
	"secs":         1000,
	"sec":          1000,
	"s":            1000,
	"minutes":      60 * 1000,
	"minute":       60 * 1000,
	"mins":         60 * 1000,
	"min":          60 * 1000,
	"m":            60 * 1000,
	"hours":        60 * 60 * 1000,
	"hour":         60 * 60 * 1000,
	"hrs":          60 * 60 * 1000,
	"hr":           60 * 60 * 1000,
	"h":            60 * 60 * 1000,
	"days":         24 * 60 * 60 * 1000,
	"day":          24 * 60 * 60 * 1000,
	"d":            24 * 60 * 60 * 1000,
	"weeks":        7 * 24 * 60 * 60 * 1000,
	"week":         7 * 24 * 60 * 60 * 1000,
	"w":            7 * 24 * 60 * 60 * 1000,
	"years":        365.25 * 24 * 60 * 60 * 1000,
	"year":         365.25 * 24 * 60 * 60 * 1000,
	"yrs":          365.25 * 24 * 60 * 60 * 1000,
	"yr":           365.25 * 24 * 60 * 60 * 1000,
	"y":            365.25 * 24 * 60 * 60 * 1000,
}

// ParseDuration 按 ms 库的语法解析时长字符串，无单位的数字按毫秒计，结果向负无穷取整到纳秒，超出 time.Duration 范围时饱和到其上限或下限。
func ParseDuration(s string) (time.Duration, error) {
	if len(s) > maxDurationInputLength {
		return 0, fmt.Errorf("invalid duration: longer than %d characters", maxDurationInputLength)
	}
	match := durationPattern.FindStringSubmatch(s)
	if match == nil {
		return 0, fmt.Errorf("invalid duration %q", s)
	}
	unit := strings.ToLower(match[2])
	if unit == "" {
		unit = "ms"
	}
	unitMillis, ok := durationUnitMillis[unit]
	if !ok {
		return 0, fmt.Errorf("invalid duration %q: unknown unit %q", s, match[2])
	}
	n, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: %w", s, err)
	}
	nanos := math.Floor(n * unitMillis * float64(time.Millisecond))
	switch {
	case nanos >= math.MaxInt64:
		return math.MaxInt64, nil
	case nanos < math.MinInt64:
		return math.MinInt64, nil
	}
	return time.Duration(nanos), nil
}

// TokenLifetimeSeconds 把时长折算为 token 的有效秒数，即毫秒数除以 1000 后向负无穷取整。
func TokenLifetimeSeconds(d time.Duration) int64 {
	seconds := d / time.Second
	if d%time.Second < 0 {
		seconds--
	}
	return int64(seconds)
}
