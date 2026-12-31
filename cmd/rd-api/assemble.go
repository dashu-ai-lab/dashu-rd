package main

import (
	"database/sql"
	"net/http"

	"github.com/dashu-ai-lab/dashu-rd/internal/infrastructure/dbconn"
	"github.com/dashu-ai-lab/dashu-rd/internal/integration"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	projectstore "github.com/dashu-ai-lab/dashu-rd/internal/project/infrastructure"
	rdapp "github.com/dashu-ai-lab/dashu-rd/internal/rd/application"
	rdstore "github.com/dashu-ai-lab/dashu-rd/internal/rd/infrastructure"
	"github.com/dashu-ai-lab/dashu-rd/internal/transport"
)

// External 是生产装配必需注入的真实权威适配；缺项失败关闭、不回落演示适配器。
type External struct {
	Directory projectapp.Directory
	Resources projectapp.Resources
	Approval  projectapp.Approval
	Clock     projectapp.Clock
	Authority rdapp.ProjectAuthority
	Artifacts rdapp.ArtifactAuthority
	Git       rdapp.GitAuthority
	Policy    rdapp.PolicyAuthority
}

func (e External) complete() bool {
	return e.Directory != nil && e.Resources != nil && e.Approval != nil && e.Clock != nil &&
		e.Authority != nil && e.Artifacts != nil && e.Git != nil && e.Policy != nil
}

// assemble 是唯一装配分面：production 接两库真实角色，isolated 用显式隔离适配。
// 两者共用同一私有 HTTP 监听与两域应用端口，不生成独立服务身份或域名。
func assemble(cfg Config, external External) (*http.Server, func(), error) {
	if cfg.Mode == ModeIsolated {
		harness := integration.NewHarness(cfg.ProjectEnable, cfg.RDEnable)
		return &http.Server{Addr: cfg.Address, Handler: harness.Handler}, func() {}, nil
	}
	if !external.complete() {
		return nil, nil, specconst.New(specconst.DependencyDown)
	}
	projectDB, err := dbconn.Open(cfg.SQLDriver, cfg.ProjectDSN, cfg.ProjectRole)
	if err != nil {
		return nil, nil, err
	}
	rdDB, err := dbconn.Open(cfg.SQLDriver, cfg.RDDsn, cfg.RDRole)
	if err != nil {
		_ = projectDB.Close()
		return nil, nil, err
	}
	projectService := projectapp.NewService(projectapp.Dependencies{
		Repository: projectstore.NewPGStore(projectDB), Directory: external.Directory,
		Resources: external.Resources, Approval: external.Approval, Clock: external.Clock})
	rdService := rdapp.NewService(rdapp.Dependencies{
		Repository: rdstore.NewPGStore(rdDB), Project: external.Authority,
		Artifacts: external.Artifacts, Git: external.Git, Policy: external.Policy})
	handler := transport.NewHandler(transport.Ports{Project: projectService, RD: rdService,
		ProjectEnabled: cfg.ProjectEnable, RDEnabled: cfg.RDEnable})
	closeFn := func() {
		_ = projectDB.Close()
		_ = rdDB.Close()
	}
	return &http.Server{Addr: cfg.Address, Handler: handler}, closeFn, nil
}

// drivers 返回已注册驱动名称，供生产装配显式检查，不隐式注册第三方驱动。
func drivers() []string { return sql.Drivers() }
