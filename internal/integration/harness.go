// Package integration 提供隔离联调入口与显式注入的外部权威适配。
// 生产装配 MUST NOT 注入本包适配器；这里只用于开发线可复验证据。
package integration

import (
	"time"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	projectstore "github.com/dashu-ai-lab/dashu-rd/internal/project/infrastructure"
	rdapp "github.com/dashu-ai-lab/dashu-rd/internal/rd/application"
	rddomain "github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
	rdstore "github.com/dashu-ai-lab/dashu-rd/internal/rd/infrastructure"
	"github.com/dashu-ai-lab/dashu-rd/internal/transport"
)

// Failures 是可控故障注入开关，用于覆盖依赖不可用与缺项边界。
type Failures struct {
	Directory bool
	Resources bool
	Artifacts bool
	Git       bool
	Policy    bool
	Approval  bool
}

// Adapters 是隔离环境内显式注入的确定性端口实现，不改写进程全局行为。
type Adapters struct {
	Failures    Failures
	Members     map[string]bool
	Resources   map[string]bool
	Refs        map[string]bool
	Commits     map[string]bool
	CheckResult string
	Required    []string
	ApprovalID  string
	Clock       time.Time
}

// 隔离夹具的固定时点；测试不读取本机时钟，保证同条件复测。
const fixtureClockYear = 2026

// NewAdapters 构造隔离适配器；默认权威可用、证据按显式集合判定。
func NewAdapters() *Adapters {
	return &Adapters{Members: map[string]bool{}, Resources: map[string]bool{},
		Refs: map[string]bool{}, Commits: map[string]bool{}, CheckResult: "PASS",
		Required: []string{rddomain.KindTest},
		Clock:    time.Date(fixtureClockYear, time.December, 31, 0, 0, 0, 0, time.UTC)}
}

func (a *Adapters) ActiveMember(_ contract.Scope, employeeRef string) bool {
	return !a.Failures.Directory && a.Members[employeeRef]
}

func (a *Adapters) TeamManager(_ contract.Scope, _, employeeRef string) bool {
	return !a.Failures.Directory && a.Members[employeeRef]
}

func (a *Adapters) CreationAllowed(scope contract.Scope, _ string) bool {
	return !a.Failures.Directory && scope.Actor != ""
}

func (a *Adapters) Visible(_ contract.Scope, _, ref string) (bool, error) {
	if a.Failures.Resources {
		return false, specconst.New(specconst.DependencyDown)
	}
	return a.Resources[ref], nil
}

func (a *Adapters) Now() time.Time { return a.Clock }

func (a *Adapters) Submit(_ projectapp.AcceptanceInput, _ string) (string, error) {
	if a.Failures.Approval {
		return "", specconst.New(specconst.UpstreamTimeout)
	}
	return a.ApprovalID, nil
}

func (a *Adapters) Decision(_ string) (projectapp.ApprovalDecision, error) {
	return projectapp.ApprovalDecision{}, specconst.New(specconst.NotFound)
}

func (a *Adapters) Readable(_ contract.Scope, ref string) (bool, error) {
	if a.Failures.Artifacts {
		return false, specconst.New(specconst.DependencyDown)
	}
	return a.Refs[ref], nil
}

func (a *Adapters) Confirm(_ contract.Scope, _, _, commit string) (bool, error) {
	if a.Failures.Git {
		return false, specconst.New(specconst.DependencyDown)
	}
	return a.Commits[commit], nil
}

func (a *Adapters) CheckStatus(_ contract.Scope, _, _ string) (string, error) {
	if a.Failures.Git {
		return "", specconst.New(specconst.DependencyDown)
	}
	return a.CheckResult, nil
}

func (a *Adapters) RequiredKinds(_ contract.Scope, _ string) ([]string, error) {
	if a.Failures.Policy {
		return nil, specconst.New(specconst.DependencyDown)
	}
	return a.Required, nil
}

// ProjectAuthority 把项目域应用端口适配为研发域调用方定义的窄端口。
type ProjectAuthority struct {
	Service *projectapp.Service
	Codes   map[string]codeRelation
}

type codeRelation struct {
	RelationRef string
	Revision    int64
}

// NewProjectAuthority 构造同宿主应用端口交接；不导入项目域仓储。
func NewProjectAuthority(service *projectapp.Service) *ProjectAuthority {
	return &ProjectAuthority{Service: service, Codes: map[string]codeRelation{}}
}

func (a *ProjectAuthority) CurrentFact(scope contract.Scope, projectID,
	requirementID string) (rdapp.Fact, error) {
	fact, err := a.Service.CurrentFact(scope, projectID, requirementID)
	if err != nil {
		return rdapp.Fact{}, err
	}
	return rdapp.Fact{ProjectID: fact.ProjectID, RequirementID: fact.RequirementID,
		VersionID: fact.VersionID, Revision: fact.Revision, Stage: fact.Stage,
		MainTaskID: fact.MainTaskID, AssigneeRef: fact.AssigneeRef,
		PrimaryServiceRef: fact.PrimaryServiceRef, RepositoryID: fact.RepositoryID,
		BaselineCommit: fact.BaselineCommit}, nil
}

func (a *ProjectAuthority) CodeRelation(_ contract.Scope, projectID,
	codeRef string) (string, int64, bool) {
	relation, ok := a.Codes[projectID+"/"+codeRef]
	return relation.RelationRef, relation.Revision, ok
}

// RegisterCode 登记项目域已授权的 CODE 关系修订，供逐仓验权回读。
func (a *ProjectAuthority) RegisterCode(projectID, codeRef, relationRef string, revision int64) {
	a.Codes[projectID+"/"+codeRef] = codeRelation{RelationRef: relationRef, Revision: revision}
}

// Harness 汇总隔离联调所需的全部端口与入口，测试可复验且不改进程全局状态。
type Harness struct {
	Adapters  *Adapters
	Project   *projectapp.Service
	RD        *rdapp.Service
	Handler   *transport.Handler
	Authority *ProjectAuthority
}

// NewHarness 建立内存仓储、窄端口与统一 HTTP 装配点；两域各自独立仓储。
func NewHarness(projectEnabled, rdEnabled bool) *Harness {
	adapters := NewAdapters()
	projectRepository := projectstore.NewStore()
	rdRepository := rdstore.NewStore()
	projectService := projectapp.NewService(projectapp.Dependencies{
		Repository: projectRepository, Directory: adapters,
		Resources: adapters, Approval: adapters, Clock: adapters})
	authority := NewProjectAuthority(projectService)
	rdService := rdapp.NewService(rdapp.Dependencies{Repository: rdRepository,
		Project: authority, Artifacts: adapters, Git: adapters, Policy: adapters})
	return &Harness{Adapters: adapters, Project: projectService, RD: rdService,
		Authority: authority,
		Handler: transport.NewHandler(transport.Ports{Project: projectService, RD: rdService,
			ProjectEnabled: projectEnabled, RDEnabled: rdEnabled})}
}
