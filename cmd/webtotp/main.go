// Command webtotp 启动同时提供 API 与 Web 前端的单进程服务器。
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// main 把进程参数、环境、工作目录、标准输出与停止信号交给 run，并以其返回值退出。
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ctx.Done()
		stop()
	}()
	code := run(ctx, os.Args[1:], os.LookupEnv, ".", os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
