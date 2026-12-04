package i18n

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// skippedDirs 是扫描 Go 源码时跳过的目录名。
var skippedDirs = []string{"web", "node_modules", "vendor", "testdata"}

// moduleRoot 从当前工作目录向上查找 go.mod 所在目录。
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		} else if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("stat go.mod in %s: %v", dir, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above the working directory")
		}
		dir = parent
	}
}

// translatedKeys 收集模块内非测试 Go 源码中 Translate 调用的键，第二个实参不是字符串字面量时终止测试。
func translatedKeys(t *testing.T) map[string][]string {
	t.Helper()
	root := moduleRoot(t)
	fset := token.NewFileSet()
	keys := map[string][]string{}
	var nonLiteral []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %s: %w", path, err)
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || slices.Contains(skippedDirs, name) {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Translate" || len(call.Args) != 2 {
				return true
			}
			pos := fset.Position(call.Pos())
			rel, relErr := filepath.Rel(root, pos.Filename)
			if relErr != nil {
				rel = pos.Filename
			}
			where := fmt.Sprintf("%s:%d", rel, pos.Line)
			lit, ok := call.Args[1].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				nonLiteral = append(nonLiteral, where)
				return true
			}
			key, unquoteErr := strconv.Unquote(lit.Value)
			if unquoteErr != nil {
				nonLiteral = append(nonLiteral, where)
				return true
			}
			keys[key] = append(keys[key], where)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scan Go sources under %s: %v", root, err)
	}
	if len(nonLiteral) > 0 {
		t.Fatalf("Translate calls whose key is not a string literal cannot be checked against the locale files: %s", strings.Join(nonLiteral, ", "))
	}
	return keys
}

// flattenKeys 把嵌套的翻译树展开为点分键集合。
func flattenKeys(prefix string, tree map[string]any, out map[string]bool) {
	for name, value := range tree {
		key := name
		if prefix != "" {
			key = prefix + "." + name
		}
		if child, ok := value.(map[string]any); ok {
			flattenKeys(key, child, out)
			continue
		}
		out[key] = true
	}
}

// localeKeys 读取每个受支持语言的内嵌语言文件并返回其点分键集合。
func localeKeys(t *testing.T) map[string]map[string]bool {
	t.Helper()
	c := loadCatalog(t)
	result := make(map[string]map[string]bool, len(Supported))
	for _, lang := range Supported {
		keys := map[string]bool{}
		flattenKeys("", c.trees[lang], keys)
		result[lang] = keys
	}
	return result
}

func TestLocaleKeysAreReferencedByTranslate(t *testing.T) {
	referenced := translatedKeys(t)
	for lang, keys := range localeKeys(t) {
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			if _, ok := referenced[key]; !ok {
				t.Errorf("locales/%s.json: key %q is not referenced by any Translate call in Go sources", lang, key)
			}
		}
	}
}

func TestLocaleKeySetsMatch(t *testing.T) {
	all := localeKeys(t)
	base := all[DefaultLanguage]
	for _, lang := range Supported {
		if lang == DefaultLanguage {
			continue
		}
		keys := all[lang]
		for _, key := range slices.Sorted(maps.Keys(base)) {
			if !keys[key] {
				t.Errorf("locales/%s.json: missing key %q present in locales/%s.json", lang, key, DefaultLanguage)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			if !base[key] {
				t.Errorf("locales/%s.json: extra key %q absent from locales/%s.json", lang, key, DefaultLanguage)
			}
		}
	}
}

func TestTranslatedKeysExistInEveryLocale(t *testing.T) {
	referenced := translatedKeys(t)
	if len(referenced) == 0 {
		t.Fatal("found no Translate calls in Go sources")
	}
	all := localeKeys(t)
	for _, key := range slices.Sorted(maps.Keys(referenced)) {
		for _, lang := range Supported {
			if !all[lang][key] {
				t.Errorf("locales/%s.json: missing key %q used at %s", lang, key, strings.Join(referenced[key], ", "))
			}
		}
	}
}
