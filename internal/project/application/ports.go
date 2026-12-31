// Package application 定义项目域用例与由调用方声明的外部权威端口。
// 端口构造注入，不导入传输层、数据库驱动或研发协作域仓储。
package application

import (
	"time"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// Repository 是项目管理域唯一持久化端口，由独立库适配器实现。
type Repository interface {
	Project(scope contract.Scope, id string) (domain.Project, bool)
	Projects(scope contract.Scope) []domain.Project
	PutProject(project domain.Project) error
	ServiceBinding(scope contract.Scope, projectID, id string) (domain.ServiceBinding, bool)
	PutServiceBinding(binding domain.ServiceBinding) error
	ServiceBindings(scope contract.Scope, projectID string) []domain.ServiceBinding
	CodeBinding(scope contract.Scope, projectID, id string) (domain.CodeBinding, bool)
	PutCodeBinding(binding domain.CodeBinding) error
	Requirement(scope contract.Scope, projectID, id string) (domain.Requirement, bool)
	PutRequirement(requirement domain.Requirement) error
	Requirements(scope contract.Scope, projectID string) []domain.Requirement
	Version(scope contract.Scope, projectID, requirementID, id string) (domain.RequirementVersion, bool)
	PutVersion(version domain.RequirementVersion) error
	Assignment(scope contract.Scope, projectID, requirementID, id string) (domain.Assignment, bool)
	PutAssignment(assignment domain.Assignment) error
	Submission(scope contract.Scope, projectID, requirementID, id string) (domain.AcceptanceSubmission, bool)
	PutSubmission(submission domain.AcceptanceSubmission) error
	Decision(scope contract.Scope, projectID, id string) (domain.Decision, bool)
	PutDecision(decision domain.Decision) error
	LookupOperation(key string) (contract.OperationRecord, bool)
	PutOperation(record contract.OperationRecord) error
}

// Directory 在线核验同租户有效员工与团队管理者资格。
type Directory interface {
	ActiveMember(scope contract.Scope, employeeRef string) bool
	TeamManager(scope contract.Scope, teamRef, employeeRef string) bool
	CreationAllowed(scope contract.Scope, teamRef string) bool
}

// Resources 在线核验已登记 SERVICE／CODE 可见性与绑定权限。
type Resources interface {
	Visible(scope contract.Scope, kind, resourceRef string) (bool, error)
}

// Approval 是审批权威端口：受理验收提交与具名决定都归对方权威。
type Approval interface {
	Submit(input AcceptanceInput, key string) (string, error)
	Decision(submissionID string) (ApprovalDecision, error)
}

// AcceptanceInput 是审批服务读回的不可变验收输入，不重复录入证据。
type AcceptanceInput struct {
	InputRef       string
	VersionID      string
	CriteriaDigest string
	TaskIDs        []string
	DeliveryRound  int64
	CandidateRefs  []string
	EvidenceRefs   []string
	OwnerRef       string
}

// ApprovalDecision 是具名验收决定；受理不等于通过。
type ApprovalDecision struct {
	SubmissionID   string
	VersionID      string
	CriteriaDigest string
	DeliveryRound  int64
	Approved       bool
	SignerRef      string
}

// Clock 由组合根注入，避免领域层读取系统时钟造成不可复验测试。
type Clock interface {
	Now() time.Time
}

// Dependencies 汇总应用端口；外部调用在本域事务外，失败一律关闭。
type Dependencies struct {
	Repository Repository
	Directory  Directory
	Resources  Resources
	Approval   Approval
	Clock      Clock
}

// operationStore 把 Repository 收敛为命令执行器所需的最小接口。
type operationStore struct {
	repo Repository
}

func (s operationStore) Lookup(key string) (contract.OperationRecord, bool) {
	return s.repo.LookupOperation(key)
}

func (s operationStore) Save(record contract.OperationRecord) error {
	return s.repo.PutOperation(record)
}
