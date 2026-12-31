// Package application 定义研发协作域用例与外部权威端口。
// 端口由调用方声明、组合根注入；研发域单向依赖项目权威，不导入项目域仓储。
package application

import (
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

// Fact 是项目域权威 API 在线回读的当前事实，研发域只消费不改写。
type Fact struct {
	ProjectID         string
	RequirementID     string
	VersionID         string
	Revision          int64
	Stage             string
	MainTaskID        string
	AssigneeRef       string
	PrimaryServiceRef string
	RepositoryID      string
	BaselineCommit    string
}

// ProjectAuthority 由项目域应用端口适配，同进程交接也执行同等验权。
type ProjectAuthority interface {
	CurrentFact(scope contract.Scope, projectID, requirementID string) (Fact, error)
	CodeRelation(scope contract.Scope, projectID, codeRef string) (relationRef string, revision int64, ok bool)
}

// ArtifactAuthority 在线读回不可变成果 Ref 及证据 Ref。
type ArtifactAuthority interface {
	Readable(scope contract.Scope, ref string) (bool, error)
}

// GitAuthority 核对仓库、确切 ref 与完整对象 ID；不读独立 CI 运行。
type GitAuthority interface {
	Confirm(scope contract.Scope, repositoryID, relationRef, commitSHA string) (bool, error)
	CheckStatus(scope contract.Scope, repositoryID, commitSHA string) (string, error)
}

// PolicyAuthority 给出当前轮次适用的必需证据种类；未知一律失败关闭。
type PolicyAuthority interface {
	RequiredKinds(scope contract.Scope, requirementID string) ([]string, error)
}

// Repository 是 rd_collaboration 单库端口，作用域组合键与项目库完全独立。
type Repository interface {
	Binding(scope contract.Scope, requirementID, id string) (domain.SpecBinding, bool)
	Bindings(scope contract.Scope, requirementID string) []domain.SpecBinding
	PutBinding(binding domain.SpecBinding) error
	Relation(scope contract.Scope, sourceEventID string) (domain.TraceRelation, bool)
	Relations(scope contract.Scope, requirementID string) []domain.TraceRelation
	PutRelation(relation domain.TraceRelation) error
	CodeRef(scope contract.Scope, projectID, codeRef string) (domain.ProjectCodeRef, bool)
	PutCodeRef(ref domain.ProjectCodeRef) error
	EvidenceRef(scope contract.Scope, id string) (domain.AnalysisEvidenceRef, bool)
	PutEvidenceRef(ref domain.AnalysisEvidenceRef) error
	LookupOperation(key string) (contract.OperationRecord, bool)
	PutOperation(record contract.OperationRecord) error
}

// Dependencies 汇总研发域端口；权威不可用一律失败关闭。
type Dependencies struct {
	Repository Repository
	Project    ProjectAuthority
	Artifacts  ArtifactAuthority
	Git        GitAuthority
	Policy     PolicyAuthority
}

type operationStore struct{ repo Repository }

func (s operationStore) Lookup(key string) (contract.OperationRecord, bool) {
	return s.repo.LookupOperation(key)
}

func (s operationStore) Save(record contract.OperationRecord) error {
	return s.repo.PutOperation(record)
}
