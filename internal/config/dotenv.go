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

// dotEnvSegment 是待展开值的一段，ref 非空时表示一个 ${NAME} 引用，否则为字面文本。
type dotEnvSegment struct {
	text string
	ref  string
}

// dotEnvEntry 是 .env 中一个已解析、尚未展开的变量定义。
type dotEnvEntry struct {
	key      string
	segments []dotEnvSegment
}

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

// parseDotEnv 先解析 .env 全部行再展开 ${NAME}，引用先查进程环境再查本文件任意位置的定义，循环或未定义的引用展开为空串。
func parseDotEnv(content string, lookup LookupFunc) (map[string]string, error) {
	var entries []dotEnvEntry
	latest := map[string][]dotEnvSegment{}
	content = strings.TrimPrefix(content, "\ufeff")
	for i, line := range strings.Split(content, "\n") {
		entry, ok, err := parseDotEnvLine(strings.TrimSuffix(line, "\r"))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if ok {
			entries = append(entries, entry)
			latest[entry.key] = entry.segments
		}
	}
	x := &dotEnvExpander{lookup: lookup, defs: latest, done: map[string]string{}, active: map[string]bool{}}
	vars := make(map[string]string, len(latest))
	for _, e := range entries {
		vars[e.key] = x.expandKey(e.key)
	}
	return vars, nil
}

// dotEnvExpander 按需递归展开 .env 中的变量并缓存结果。
type dotEnvExpander struct {
	lookup LookupFunc
	defs   map[string][]dotEnvSegment
	done   map[string]string
	active map[string]bool
}

// expandKey 返回文件中变量 key 最后一次定义展开后的值。
func (x *dotEnvExpander) expandKey(key string) string {
	if value, ok := x.done[key]; ok {
		return value
	}
	x.active[key] = true
	var b strings.Builder
	for _, seg := range x.defs[key] {
		if seg.ref == "" {
			b.WriteString(seg.text)
		} else {
			b.WriteString(x.resolve(seg.ref))
		}
	}
	delete(x.active, key)
	x.done[key] = b.String()
	return x.done[key]
}

// resolve 返回 ${name} 的替换值。
func (x *dotEnvExpander) resolve(name string) string {
	if value, ok := x.lookup(name); ok {
		return value
	}
	if _, defined := x.defs[name]; !defined || x.active[name] {
		return ""
	}
	return x.expandKey(name)
}

// parseDotEnvLine 解析 .env 的单行，空行与注释行返回 ok 为 false。
func parseDotEnvLine(line string) (entry dotEnvEntry, ok bool, err error) {
	rest := strings.TrimLeft(line, " \t")
	if rest == "" || rest[0] == '#' {
		return dotEnvEntry{}, false, nil
	}
	if after, found := strings.CutPrefix(rest, "export"); found && after != "" && (after[0] == ' ' || after[0] == '\t') {
		rest = strings.TrimLeft(after, " \t")
	}
	end := 0
	for end < len(rest) && isDotEnvKeyByte(rest[end]) {
		end++
	}
	if end == 0 {
		return dotEnvEntry{}, false, errors.New("missing variable name")
	}
	key := rest[:end]
	rest = strings.TrimLeft(rest[end:], " \t")
	if rest == "" || rest[0] != '=' {
		return dotEnvEntry{}, false, errors.New("expected \"=\" after the variable name")
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	var segments []dotEnvSegment
	switch {
	case strings.HasPrefix(rest, "'"):
		raw, err := literalQuotedContent(rest[1:], '\'')
		if err != nil {
			return dotEnvEntry{}, false, err
		}
		segments = []dotEnvSegment{{text: raw}}
	case strings.HasPrefix(rest, "`"):
		raw, err := literalQuotedContent(rest[1:], '`')
		if err != nil {
			return dotEnvEntry{}, false, err
		}
		if segments, err = splitExpansions(raw); err != nil {
			return dotEnvEntry{}, false, err
		}
	case strings.HasPrefix(rest, "\""):
		raw, err := doubleQuotedContent(rest[1:])
		if err != nil {
			return dotEnvEntry{}, false, err
		}
		raw = strings.ReplaceAll(raw, `\n`, "\n")
		raw = strings.ReplaceAll(raw, `\r`, "\r")
		if segments, err = splitExpansions(raw); err != nil {
			return dotEnvEntry{}, false, err
		}
	default:
		raw, _, _ := strings.Cut(rest, "#")
		if segments, err = splitExpansions(strings.TrimRight(raw, " \t")); err != nil {
			return dotEnvEntry{}, false, err
		}
	}
	return dotEnvEntry{key: key, segments: segments}, true, nil
}

// literalQuotedContent 返回开引号之后、第一个 quote 之前的原文，其后只允许空白和注释。
func literalQuotedContent(s string, quote byte) (string, error) {
	closing := strings.IndexByte(s, quote)
	if closing < 0 {
		return "", errors.New("unterminated quoted value")
	}
	if !isDotEnvLineTail(s[closing+1:]) {
		return "", errors.New("unexpected characters after quoted value")
	}
	return s[:closing], nil
}

// doubleQuotedContent 返回开引号之后、闭合引号之前的原文，内部的 " 必须紧跟在反斜杠之后，存在多个可行的闭合引号时取最靠后的一个。
func doubleQuotedContent(s string) (string, error) {
	closing := -1
	for i := 0; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}
		if isDotEnvLineTail(s[i+1:]) {
			closing = i
		}
		if i == 0 || s[i-1] != '\\' {
			break
		}
	}
	if closing >= 0 {
		return s[:closing], nil
	}
	if strings.Contains(s, `"`) {
		return "", errors.New("unexpected characters after quoted value")
	}
	return "", errors.New("unterminated double-quoted value")
}

// isDotEnvLineTail 判断引号之后的剩余文本是否只含空白和可选的 # 注释。
func isDotEnvLineTail(s string) bool {
	s = strings.TrimLeft(s, " \t")
	return s == "" || s[0] == '#'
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

// splitExpansions 把值切分为字面文本与 ${NAME} 引用，\${NAME} 去掉反斜杠后按字面保留，其余 \$ 原样保留。
func splitExpansions(s string) ([]dotEnvSegment, error) {
	var (
		segments []dotEnvSegment
		b        strings.Builder
	)
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '$':
			if _, next, err := readExpansionName(s, i+3); err == nil && i+2 < len(s) && s[i+2] == '{' {
				b.WriteString(s[i+1 : next])
				i = next - 1
			} else {
				b.WriteString(s[i : i+2])
				i++
			}
		case s[i] == '$' && i+1 < len(s) && s[i+1] == '{':
			name, next, err := readExpansionName(s, i+2)
			if err != nil {
				return nil, err
			}
			if b.Len() > 0 {
				segments = append(segments, dotEnvSegment{text: b.String()})
				b.Reset()
			}
			segments = append(segments, dotEnvSegment{ref: name})
			i = next - 1
		default:
			b.WriteByte(s[i])
		}
	}
	if b.Len() > 0 {
		segments = append(segments, dotEnvSegment{text: b.String()})
	}
	return segments, nil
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
