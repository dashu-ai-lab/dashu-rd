package main

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

func validConfig() Config {
	return Config{
		Mode: ModeProduction, Environment: "prod", TenantScope: "tenant-1",
		Address: ":8443", ProjectDSN: "postgres://project", ProjectRole: "project_rw",
		RDDsn: "postgres://rd", RDRole: "rd_rw", SQLDriver: "pgx",
		TLSCert: "cert", TLSKey: "key", CAFile: "ca", Audience: specconst.HostAudience,
		SecretRef: "secret-ref", ProjectEnable: true, RDEnable: true,
	}
}

func codeOf(err error) int {
	code, _, _ := specconst.CodeOf(err)
	return code
}

// 缺环境、两库 DSN 角色围栏、TLS/CA、受众或秘密引用一律带码拒绝启动。
func TestValidateRejectsMissingConfiguration(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		code   int
	}{
		{"基线合法", func(*Config) {}, 0},
		{"缺环境", func(c *Config) { c.Environment = "" }, specconst.Invalid},
		{"缺租户作用域", func(c *Config) { c.TenantScope = "" }, specconst.Invalid},
		{"受众不匹配", func(c *Config) { c.Audience = "other-service" }, specconst.Invalid},
		{"环回地址", func(c *Config) { c.Address = "127.0.0.1:8443" }, specconst.Invalid},
		{"localhost 地址", func(c *Config) { c.Address = "localhost:8443" }, specconst.Invalid},
		{"研发启用但项目停用", func(c *Config) { c.ProjectEnable = false }, specconst.ConflictState},
		{"缺项目库 DSN", func(c *Config) { c.ProjectDSN = "" }, specconst.Invalid},
		{"缺研发库 DSN", func(c *Config) { c.RDDsn = "" }, specconst.Invalid},
		{"缺项目库角色", func(c *Config) { c.ProjectRole = "" }, specconst.Invalid},
		{"缺研发库角色", func(c *Config) { c.RDRole = "" }, specconst.Invalid},
		{"共享写角色", func(c *Config) { c.RDRole = c.ProjectRole }, specconst.Invalid},
		{"缺驱动", func(c *Config) { c.SQLDriver = "" }, specconst.Invalid},
		{"缺 TLS 证书", func(c *Config) { c.TLSCert = "" }, specconst.Invalid},
		{"缺 TLS 私钥", func(c *Config) { c.TLSKey = "" }, specconst.Invalid},
		{"缺 CA", func(c *Config) { c.CAFile = "" }, specconst.Invalid},
		{"缺秘密引用", func(c *Config) { c.SecretRef = "" }, specconst.Invalid},
		{"未知模式", func(c *Config) { c.Mode = "pilot" }, specconst.Invalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(&cfg)
			err := Validate(cfg)
			if tc.code == 0 {
				if err != nil {
					t.Fatalf("合法配置被拒：%v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("缺项配置被放行")
			}
			if codeOf(err) != tc.code {
				t.Fatalf("期望码 %d，实际 %v", tc.code, err)
			}
			if _, message, ok := specconst.CodeOf(err); !ok || message == "" {
				t.Fatal("启动拒绝缺已登记码或可安全展示描述")
			}
		})
	}
	t.Run("模块独立监听或独立注册被拒", func(t *testing.T) {
		t.Setenv("RD_MODULE_ADDR", "127.0.0.1:9443")
		if codeOf(Validate(validConfig())) != specconst.Invalid {
			t.Fatal("模块环回地址未被拒绝")
		}
		t.Setenv("RD_MODULE_ADDR", "")
		t.Setenv("RD_MODULE_NACOS", "nacos://module")
		if codeOf(Validate(validConfig())) != specconst.Invalid {
			t.Fatal("独立 Nacos 注册未被拒绝")
		}
	})
	t.Run("隔离模式不要求生产秘密但保留身份围栏", func(t *testing.T) {
		cfg := validConfig()
		cfg.Mode = ModeIsolated
		cfg.ProjectDSN, cfg.RDDsn, cfg.SecretRef = "", "", ""
		if err := Validate(cfg); err != nil {
			t.Fatalf("隔离模式被生产夹具阻塞：%v", err)
		}
		cfg.Audience = "other-service"
		if codeOf(Validate(cfg)) != specconst.Invalid {
			t.Fatal("隔离模式放行其他服务受众")
		}
	})
}

// 生产装配缺真实权威时失败关闭，不回落内存 fixture 或静态开发身份。
func TestAssembleSingleListener(t *testing.T) {
	t.Run("生产装配缺外部权威", func(t *testing.T) {
		server, closeFn, err := assemble(validConfig(), External{})
		if codeOf(err) != specconst.DependencyDown || server != nil || closeFn != nil {
			t.Fatalf("生产装配未失败关闭：%v", err)
		}
	})
	t.Run("隔离装配共用单私有监听", func(t *testing.T) {
		cfg := validConfig()
		cfg.Mode = ModeIsolated
		server, closeFn, err := assemble(cfg, External{})
		if err != nil || server == nil || closeFn == nil {
			t.Fatalf("隔离装配失败：%v", err)
		}
		if server.Addr != cfg.Address || server.Handler == nil {
			t.Fatal("隔离装配未共用同一私有监听与统一入口")
		}
		if len(drivers()) > 0 {
			for _, name := range drivers() {
				if name == "gomonkey" {
					t.Fatal("出现运行时打桩驱动")
				}
			}
		}
	})
}
