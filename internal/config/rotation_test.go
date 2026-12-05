package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rotationCurrentKey 是测试用的当前 ENCRYPTION_KEY。
const rotationCurrentKey = "current-key-0123456789abcdefghij"

// rotationNewKey 是测试用的 NEW_ENCRYPTION_KEY。
const rotationNewKey = "new-key-0123456789abcdefghijklmn"

func TestParseKeyRotationAccepts(t *testing.T) {
	cfg, err := ParseKeyRotation(mapLookup(map[string]string{
		"ENCRYPTION_KEY":     PublishedSecrets[0],
		"NEW_ENCRYPTION_KEY": rotationNewKey,
		"DATABASE_URL":       "file:/data/data.db",
	}))
	if err != nil {
		t.Fatalf("ParseKeyRotation: %v", err)
	}
	if string(cfg.CurrentKey) != PublishedSecrets[0] || string(cfg.NewKey) != rotationNewKey || cfg.DatabaseURL != "file:/data/data.db" {
		t.Fatalf("unexpected configuration: %+v", cfg)
	}
}

func TestParseKeyRotationRejects(t *testing.T) {
	tests := []struct {
		name    string
		current string
		next    string
		unset   bool
		want    []string
	}{
		{name: "missing new key", current: rotationCurrentKey, unset: true, want: []string{"NEW_ENCRYPTION_KEY is required"}},
		{name: "empty new key", current: rotationCurrentKey, next: "", want: []string{"NEW_ENCRYPTION_KEY is required"}},
		{name: "short new key", current: rotationCurrentKey, next: rotationNewKey[:31], want: []string{"NEW_ENCRYPTION_KEY must be exactly 32 bytes"}},
		{name: "long new key", current: rotationCurrentKey, next: rotationNewKey + "x", want: []string{"NEW_ENCRYPTION_KEY must be exactly 32 bytes"}},
		{name: "invalid UTF-8 new key", current: rotationCurrentKey, next: "\xff" + rotationNewKey[1:], want: []string{"NEW_ENCRYPTION_KEY must be valid UTF-8"}},
		{name: "published new key", current: rotationCurrentKey, next: PlaceholderEncryptionKey, want: []string{"NEW_ENCRYPTION_KEY equals a value published"}},
		{name: "old published new key", current: rotationCurrentKey, next: "abcdefghijklmnopqrstuvwxyz123456", want: []string{"NEW_ENCRYPTION_KEY equals a value published"}},
		{name: "unchanged key", current: rotationCurrentKey, next: rotationCurrentKey, want: []string{"NEW_ENCRYPTION_KEY equals ENCRYPTION_KEY"}},
		{name: "missing current key", next: rotationNewKey, want: []string{"ENCRYPTION_KEY is required"}},
		{name: "short current key", current: rotationCurrentKey[:31], next: rotationNewKey, want: []string{"ENCRYPTION_KEY must be exactly 32 bytes"}},
		{name: "both invalid", current: "short", next: "also-short", want: []string{"ENCRYPTION_KEY must be", "NEW_ENCRYPTION_KEY must be"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{}
			if tt.current != "" {
				vars["ENCRYPTION_KEY"] = tt.current
			}
			if !tt.unset {
				vars["NEW_ENCRYPTION_KEY"] = tt.next
			}
			_, err := ParseKeyRotation(mapLookup(vars))
			if err == nil {
				t.Fatal("ParseKeyRotation succeeded, want an error")
			}
			msg := err.Error()
			for _, w := range tt.want {
				if !strings.Contains(msg, w) {
					t.Errorf("error %q does not contain %q", msg, w)
				}
			}
			for _, v := range []string{tt.current, tt.next} {
				if len(v) >= 8 && strings.Contains(msg, v) {
					t.Errorf("error %q contains a key value", msg)
				}
			}
		})
	}
}

func TestLoadKeyRotationReadsDotEnvWithProcessPrecedence(t *testing.T) {
	dir := t.TempDir()
	content := "ENCRYPTION_KEY=" + rotationNewKey + "\nNEW_ENCRYPTION_KEY=" + rotationNewKey + "\nDATABASE_URL=file:/from/dotenv.db\nJWT_SECRET=\n"
	if err := os.WriteFile(filepath.Join(dir, DotEnvFileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadKeyRotation(dir, mapLookup(map[string]string{"ENCRYPTION_KEY": rotationCurrentKey}))
	if err != nil {
		t.Fatalf("LoadKeyRotation: %v", err)
	}
	if string(cfg.CurrentKey) != rotationCurrentKey {
		t.Errorf("ENCRYPTION_KEY from the process environment did not win over .env")
	}
	if string(cfg.NewKey) != rotationNewKey || cfg.DatabaseURL != "file:/from/dotenv.db" {
		t.Errorf("values from .env not used: %+v", cfg)
	}
}
