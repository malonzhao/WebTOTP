//go:build !unix

package store

import "log/slog"

// restrictFileMode 在非 Unix 平台上不做任何事。
func restrictFileMode(string, *slog.Logger) {}
