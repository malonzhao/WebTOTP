package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DotEnvFileName 是在工作目录中查找的环境变量文件名。
const DotEnvFileName = ".env"

// LookupFunc 查找环境变量，返回其值以及该变量是否已设置，语义同 os.LookupEnv。
type LookupFunc func(key string) (string, bool)

// ReadDotEnv 读取 dir 下的 .env 文件并返回其中的变量，文件不存在时返回空结果。
func ReadDotEnv(dir string, lookup LookupFunc) (map[string]string, error) {
	path := filepath.Join(dir, DotEnvFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	vars, err := parseDotEnv(string(data), lookup)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return vars, nil
}

// parseDotEnv 解析 .env 文本，${NAME} 先查进程环境再查本文件中更早定义的变量。
func parseDotEnv(content string, lookup LookupFunc) (map[string]string, error) {
	vars := map[string]string{}
	resolve := func(name string) string {
		if value, ok := lookup(name); ok {
			return value
		}
		return vars[name]
	}
	content = strings.TrimPrefix(content, "\ufeff")
	for i, line := range strings.Split(content, "\n") {
		key, value, ok, err := parseDotEnvLine(strings.TrimSuffix(line, "\r"), resolve)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if ok {
			vars[key] = value
		}
	}
	return vars, nil
}

// parseDotEnvLine 解析 .env 的单行，空行与注释行返回 ok 为 false。
func parseDotEnvLine(line string, resolve func(string) string) (key, value string, ok bool, err error) {
	rest := strings.TrimLeft(line, " \t")
	if rest == "" || rest[0] == '#' {
		return "", "", false, nil
	}
	if after, found := strings.CutPrefix(rest, "export"); found && after != "" && (after[0] == ' ' || after[0] == '\t') {
		rest = strings.TrimLeft(after, " \t")
	}
	end := 0
	for end < len(rest) && isDotEnvKeyByte(rest[end]) {
		end++
	}
	if end == 0 {
		return "", "", false, errors.New("missing variable name")
	}
	key = rest[:end]
	rest = strings.TrimLeft(rest[end:], " \t")
	if rest == "" || rest[0] != '=' {
		return "", "", false, fmt.Errorf("expected \"=\" after variable name %s", key)
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	switch {
	case strings.HasPrefix(rest, "'"):
		closing := strings.IndexByte(rest[1:], '\'')
		if closing < 0 {
			return "", "", false, fmt.Errorf("unterminated single-quoted value for %s", key)
		}
		value = rest[1 : closing+1]
		rest = rest[closing+2:]
	case strings.HasPrefix(rest, "\""):
		value, rest, err = expandDoubleQuoted(rest[1:], resolve)
		if err != nil {
			return "", "", false, fmt.Errorf("value for %s: %w", key, err)
		}
	default:
		raw, _, _ := strings.Cut(rest, "#")
		value, err = expandValue(strings.TrimRight(raw, " \t"), resolve)
		if err != nil {
			return "", "", false, fmt.Errorf("value for %s: %w", key, err)
		}
		return key, value, true, nil
	}
	rest = strings.TrimLeft(rest, " \t")
	if rest != "" && rest[0] != '#' {
		return "", "", false, fmt.Errorf("unexpected characters after quoted value for %s", key)
	}
	return key, value, true, nil
}

// isDotEnvKeyByte 判断字节能否出现在 .env 变量名中，字符集与 dotenv 的 [\w.-] 一致。
func isDotEnvKeyByte(c byte) bool {
	return c == '_' || c == '.' || c == '-' ||
		(c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

// isExpansionNameByte 判断字节能否出现在 ${NAME} 引用的变量名中。
func isExpansionNameByte(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

// expandValue 展开未加引号的值中的 ${NAME} 引用，\$ 表示字面量 $。
func expandValue(s string, resolve func(string) string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '$':
			b.WriteByte('$')
			i++
		case s[i] == '$' && i+1 < len(s) && s[i+1] == '{':
			name, next, err := readExpansionName(s, i+2)
			if err != nil {
				return "", err
			}
			b.WriteString(resolve(name))
			i = next - 1
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String(), nil
}

// expandDoubleQuoted 读取双引号值直到闭合引号，处理转义与 ${NAME} 引用并返回值与引号后的剩余文本。
func expandDoubleQuoted(s string, resolve func(string) string) (value, rest string, err error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			return b.String(), s[i+1:], nil
		case c == '\\' && i+1 < len(s):
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"', '\\', '$':
				b.WriteByte(s[i+1])
			default:
				b.WriteByte('\\')
				b.WriteByte(s[i+1])
			}
			i++
		case c == '$' && i+1 < len(s) && s[i+1] == '{':
			name, next, err := readExpansionName(s, i+2)
			if err != nil {
				return "", "", err
			}
			b.WriteString(resolve(name))
			i = next - 1
		default:
			b.WriteByte(c)
		}
	}
	return "", "", errors.New("unterminated double-quoted value")
}

// readExpansionName 从 start 处读取 ${NAME} 的变量名，返回名称与右花括号之后的位置。
func readExpansionName(s string, start int) (name string, next int, err error) {
	end := start
	for end < len(s) && isExpansionNameByte(s[end]) {
		end++
	}
	if end >= len(s) || s[end] != '}' {
		return "", 0, errors.New("unterminated or invalid ${...} reference")
	}
	if end == start {
		return "", 0, errors.New("empty ${} reference")
	}
	return s[start:end], end + 1, nil
}
