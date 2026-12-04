//go:build !linux

package main

import (
	"log/slog"

	"github.com/malonzhao/WebTOTP/internal/config"
)

// dropPrivileges 在 Linux 以外的平台上不降权，直接返回 nil。
func dropPrivileges(string, config.LookupFunc, *slog.Logger) error {
	return nil
}
