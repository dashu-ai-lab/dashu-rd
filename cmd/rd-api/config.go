// Package main 是 dashu-rd 唯一组合根：Load／Validate／assemble 三个分面。
// 不为两个业务域配置环回地址、独立监听或独立 Nacos 注册。
package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 运行模式；production 不回落内存夹具或静态开发身份。
const (
	ModeProduction = "production"
	ModeIsolated   = "isolated"
)

// Config 是启动必需配置；租户作用域、受众与秘密引用均来自可信环境。
type Config struct {
	Mode          string
	Environment   string
	TenantScope   string
	Address       string
	ProjectDSN    string
	ProjectRole   string
	RDDsn         string
	RDRole        string
	SQLDriver     string
	TLSCert       string
	TLSKey        string
	CAFile        string
	Audience      string
	SecretRef     string
	ProjectEnable bool
	RDEnable      bool
}

// Load 从可信环境读取配置，不采信报文自报身份与受众。
func Load() Config {
	return Config{
		Mode: env("RD_MODE"), Environment: env("RD_ENVIRONMENT"),
		TenantScope: env("RD_TENANT_SCOPE"), Address: env("RD_HTTP_ADDR"),
		ProjectDSN: env("RD_PROJECT_DSN"), ProjectRole: env("RD_PROJECT_ROLE"),
		RDDsn: env("RD_RD_DSN"), RDRole: env("RD_RD_ROLE"),
		SQLDriver: env("RD_SQL_DRIVER"), TLSCert: env("RD_TLS_CERT"),
		TLSKey: env("RD_TLS_KEY"), CAFile: env("RD_CA_FILE"),
		Audience: env("RD_AUDIENCE"), SecretRef: env("RD_SECRET_REF"),
		ProjectEnable: boolEnv("RD_PROJECT_ENABLED"), RDEnable: boolEnv("RD_RD_ENABLED"),
	}
}

func env(name string) string { return strings.TrimSpace(os.Getenv(name)) }

func boolEnv(name string) bool {
	value, err := strconv.ParseBool(env(name))
	return err == nil && value
}

// Validate 强制校验环境、作用域、两库 DSN 角色围栏、TLS/CA、受众与秘密引用。
// 缺项一律带已登记码与可安全展示描述拒绝启动，且不回落试点或内存 fixture。
func Validate(cfg Config) error {
	if cfg.Mode != ModeProduction && cfg.Mode != ModeIsolated {
		return specconst.New(specconst.Invalid)
	}
	if cfg.Environment == "" || cfg.TenantScope == "" || cfg.Audience != specconst.HostAudience {
		return specconst.New(specconst.Invalid)
	}
	if cfg.Address == "" || strings.Contains(cfg.Address, "localhost") ||
		strings.HasPrefix(cfg.Address, "127.0.0.1") {
		return specconst.New(specconst.Invalid)
	}
	if env("RD_MODULE_ADDR") != "" || env("RD_MODULE_NACOS") != "" {
		return specconst.New(specconst.Invalid)
	}
	if cfg.RDEnable && !cfg.ProjectEnable {
		return specconst.New(specconst.ConflictState)
	}
	if cfg.Mode != ModeProduction {
		return nil
	}
	if cfg.ProjectDSN == "" || cfg.RDDsn == "" || cfg.ProjectRole == "" || cfg.RDRole == "" ||
		cfg.SQLDriver == "" || cfg.TLSCert == "" || cfg.TLSKey == "" || cfg.CAFile == "" ||
		cfg.SecretRef == "" {
		return specconst.New(specconst.Invalid)
	}
	if cfg.ProjectRole == cfg.RDRole {
		return specconst.New(specconst.Invalid)
	}
	return nil
}
