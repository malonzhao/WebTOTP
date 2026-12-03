package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// DefaultLanguage 是协商失败或缺少翻译时使用的语言。
const DefaultLanguage = "en"

// Supported 是受支持的语言代码，每个都对应 locales 目录下的一个文件。
var Supported = []string{"en", "zh-CN", "zh-TW"}

// localeFiles 是内嵌的语言文件。
//
//go:embed locales/*.json
var localeFiles embed.FS

// Catalog 是已加载的各语言翻译树，可并发读取。
type Catalog struct {
	trees map[string]map[string]any
}

// Load 解析内嵌的全部语言文件，任一文件缺失或不是 JSON 对象时返回错误。
func Load() (*Catalog, error) {
	c := &Catalog{trees: make(map[string]map[string]any, len(Supported))}
	for _, lang := range Supported {
		name := "locales/" + lang + ".json"
		raw, err := localeFiles.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("i18n: read %s: %w", name, err)
		}
		var tree map[string]any
		if err := json.Unmarshal(raw, &tree); err != nil {
			return nil, fmt.Errorf("i18n: parse %s: %w", name, err)
		}
		if tree == nil {
			return nil, fmt.Errorf("i18n: parse %s: not a JSON object", name)
		}
		c.trees[lang] = tree
	}
	return c, nil
}

// Translate 返回点分键在指定语言下的文本，缺失时回退到英文，英文也缺失时返回键本身。
func (c *Catalog) Translate(lang, key string) string {
	tree, ok := c.trees[lang]
	if !ok {
		tree = c.trees[DefaultLanguage]
	}
	parts := strings.Split(key, ".")
	value, found := lookup(tree, parts)
	if !found {
		value, found = lookup(c.trees[DefaultLanguage], parts)
		if !found {
			return key
		}
	}
	if s, ok := value.(string); ok {
		return s
	}
	return key
}

// lookup 沿键路径逐层查找翻译树中的值。
func lookup(tree map[string]any, parts []string) (any, bool) {
	var value any = tree
	for _, part := range parts {
		node, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok = node[part]
		if !ok {
			return nil, false
		}
	}
	return value, true
}

// candidate 是 Accept-Language 中的一项及其质量值。
type candidate struct {
	code    string
	quality float64
}

// Negotiate 从 Accept-Language 头中按 q 值降序（q 值相同保持原序、无法解析的排在最后）选出第一个受支持的语言，都不支持时依次尝试主语言子标签。
func Negotiate(acceptLanguage string) string {
	if acceptLanguage == "" {
		return DefaultLanguage
	}
	items := strings.Split(acceptLanguage, ",")
	candidates := make([]candidate, 0, len(items))
	for _, item := range items {
		fields := strings.Split(strings.TrimSpace(item), ";")
		quality := 1.0
		if len(fields) > 1 && fields[1] != "" {
			quality = qualityValue(fields[1])
		}
		candidates = append(candidates, candidate{code: fields[0], quality: quality})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		switch {
		case a.quality > b.quality:
			return -1
		case a.quality < b.quality:
			return 1
		default:
			return 0
		}
	})
	language := DefaultLanguage
	for _, c := range candidates {
		if slices.Contains(Supported, c.code) {
			language = c.code
			break
		}
	}
	if language == DefaultLanguage {
		for _, c := range candidates {
			base, _, _ := strings.Cut(c.code, "-")
			if slices.Contains(Supported, base) {
				language = base
				break
			}
		}
	}
	return language
}

// jsNumberPrefix 匹配 JavaScript parseFloat 能识别的数字前缀。
var jsNumberPrefix = regexp.MustCompile(`^[+-]?(?:Infinity|(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)`)

// qualityValue 按 parseFloat(field.split("=")[1]) 的语义解析质量值，无法解析时返回负无穷。
func qualityValue(field string) float64 {
	parts := strings.Split(field, "=")
	if len(parts) < 2 {
		return math.Inf(-1)
	}
	text := strings.TrimLeftFunc(parts[1], unicode.IsSpace)
	match := jsNumberPrefix.FindString(text)
	if match == "" {
		return math.Inf(-1)
	}
	switch strings.TrimLeft(match, "+-") {
	case "Infinity":
		if strings.HasPrefix(match, "-") {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	v, err := strconv.ParseFloat(match, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return math.Inf(-1)
	}
	return v
}
