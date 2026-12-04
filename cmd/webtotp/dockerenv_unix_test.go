//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// dockerEnvExample 是 Compose 示例环境文件的位置。
const dockerEnvExample = "../../docker/.env.example"

// TestNewDatabaseWithDockerEnvExampleFails 对应场景 “New installation with the example Compose values”：以 docker/.env.example 原样作为 .env 在空数据目录上启动时非零退出、点名三个密钥变量且不建任何表。
func TestNewDatabaseWithDockerEnvExampleFails(t *testing.T) {
	example, err := os.ReadFile(dockerEnvExample)
	if err != nil {
		t.Fatal(err)
	}
	work := emptyWorkDir(t)
	writeFile(t, work, ".env", string(example))
	root := t.TempDir()
	home := filepath.Join(root, "home")
	tmp := filepath.Join(root, "tmp")
	for _, dir := range []string{home, tmp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	port := freePort(t)
	env := testEnv{
		"HOME":         home,
		"TMPDIR":       tmp,
		"PORT":         strconv.Itoa(port),
		"DATABASE_URL": "file:" + databasePath(root),
	}
	expectStartupFailure(t, env, work, port, []string{
		"ENCRYPTION_KEY equals a value published",
		"JWT_SECRET equals a value published",
		"JWT_REFRESH_SECRET equals a value published",
	})
	assertNoTables(t, databasePath(root))
}
