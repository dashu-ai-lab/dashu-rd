// Package domain 只声明项目管理域的业务实体、状态轴与不变量。
// 不导入传输、数据库或研发协作域的任何设施。
package domain

import (
	"strconv"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
)

// 名册角色与项目生命周期；唯一 OWNER 由聚合修订条件写保证。
const (
	RoleOwner          = "OWNER"
	RoleAdmin          = "ADMIN"
	RoleMember         = "MEMBER"
	StateActive        = "ACTIVE"
	StateArchived      = "ARCHIVED"
	BindingActive      = "ACTIVE"
	BindingUnbound     = "UNBOUND"
	RelationPrimary    = "PRIMARY"
	RelationDependency = "DEPENDENCY"
)

// 需求业务阶段是设计语义，不是任务中心或审批权威的状态枚举。
const (
	StageUnassigned         = "UNASSIGNED"
	StageReady              = "READY"
	StageInProgress         = "IN_PROGRESS"
	StageAwaitingAcceptance = "AWAITING_ACCEPTANCE"
	StagePaused             = "PAUSED"
	StageCancelled          = "CANCELLED"
	StageClosed             = "CLOSED"
)

// 验收提交交接状态，不是审批决定。
const (
	SubmissionReconciliation = "PENDING_RECONCILIATION"
	SubmissionAccepted       = "ACCEPTED"
	SubmissionInvalidated    = "INVALIDATED"
	SubmissionRejected       = "REJECTED"
)

// Project 是原生项目聚合：作用域、唯一 OWNER、团队引用、名册与修订。
type Project struct {
	Scope      contract.Scope
	ID         string
	TeamRef    string
	OwnerRef   string
	Revision   int64
	State      string
	Members    map[string]string
	ArchiveKey string
}

// ServiceBinding 是项目与 SERVICE 的关系及修订，不授予源码或环境权限。
type ServiceBinding struct {
	Scope      contract.Scope
	ID         string
	ProjectID  string
	ServiceRef string
	Relation   string
	Revision   int64
	State      string
}

// CodeBinding 是项目与已登记 CODE 的关系及修订，不隐含代码访问授权。
type CodeBinding struct {
	Scope           contract.Scope
	ID              string
	ProjectID       string
	CodeResourceRef string
	Revision        int64
	State           string
}

// Requirement 是需求聚合：当前修订、当前不可变版本、业务阶段与负责人。
type Requirement struct {
	Scope            contract.Scope
	ID               string
	ProjectID        string
	Revision         int64
	CurrentVersionID string
	Stage            string
	AssigneeRef      string
	MainTaskID       string
	CriteriaDigest   string
	AcceptanceOwner  string
	PendingIntent    string
}

// RequirementVersion 是不可变需求版本，追加新行而非原地更新。
type RequirementVersion struct {
	Scope          contract.Scope
	ID             string
	RequirementID  string
	ProjectID      string
	VersionSeq     int64
	CriteriaDigest string
	Digest         string
}

// Assignment 是首次分派的原回执，按 assignment_id 精确定位。
type Assignment struct {
	Scope         contract.Scope
	ID            string
	RequirementID string
	ProjectID     string
	VersionID     string
	AssigneeRef   string
	Revision      int64
	AssignedAt    string
}

// AcceptanceSubmission 只持提交意图与审批引用，不建本地审批权威。
type AcceptanceSubmission struct {
	Scope          contract.Scope
	ID             string
	RequirementID  string
	ProjectID      string
	VersionID      string
	CriteriaDigest string
	DeliveryRound  int64
	Status         string
	ApprovalID     string
	Revision       int64
	InputRef       string
}

// Decision 是项目范围的具名决议，不是批准或验收事实。
type Decision struct {
	Scope       contract.Scope
	ID          string
	ProjectID   string
	EvidenceRef string
	Summary     string
}

// ETag 绑定同一对象与聚合修订的强标签，客户端原样传递。
func ETag(id string, revision int64) string {
	return `"` + id + "-" + strconv.FormatInt(revision, 10) + `"`
}

// transitions 按主方案 §6.1.1 状态图限定业务阶段迁移。
var transitions = map[string]map[string]bool{
	StageUnassigned: {StageReady: true, StageCancelled: true},
	StageReady:      {StageInProgress: true, StageUnassigned: true, StageCancelled: true},
	StageInProgress: {StageAwaitingAcceptance: true, StagePaused: true,
		StageUnassigned: true, StageCancelled: true},
	StageAwaitingAcceptance: {StageClosed: true, StageInProgress: true, StageReady: true,
		StageUnassigned: true, StageCancelled: true},
	StagePaused:    {StageReady: true, StageCancelled: true},
	StageCancelled: {StageUnassigned: true},
	StageClosed:    {StageUnassigned: true},
}

// CanTransition 判定阶段迁移是否合法；任务终态不参与本域状态图。
func CanTransition(from, to string) bool {
	if allowed, ok := transitions[from]; ok {
		return allowed[to]
	}
	return false
}

// IsStage 判定阶段是否属于七态设计语义。
func IsStage(value string) bool {
	_, ok := transitions[value]
	return ok
}
