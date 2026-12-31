package main

import (
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// main 只做 Load／Validate／assemble 三段启动，不写业务事实、不注册候选路由。
func main() {
	cfg := Load()
	if err := Validate(cfg); err != nil {
		code, message, _ := specconst.CodeOf(err)
		log.Printf("启动校验失败 code=%d message=%s", code, message)
		os.Exit(1)
	}
	server, closeFn, err := assemble(cfg, External{})
	if err != nil {
		code, message, _ := specconst.CodeOf(err)
		log.Printf("装配失败 code=%d message=%s", code, message)
		os.Exit(1)
	}
	defer closeFn()
	var serveErr error
	if cfg.Mode == ModeProduction {
		serveErr = server.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
	} else {
		serveErr = server.ListenAndServe()
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		log.Printf("监听终止 code=%d message=%s", specconst.DatabaseDown, "宿主监听停止")
		os.Exit(1)
	}
}
