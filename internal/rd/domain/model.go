// Package domain 只声明研发协作域的引用实体、关系种类与判定口径。
// 不导入传输、数据库或项目管理域仓储，不持有项目/需求正文与源码索引。
package domain

import "github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"

// 绑定与关系引用状态，与 rd_collaboration 库的 CHECK 约束一致。
const (
	BindingActive     = "ACTIVE"
	BindingSuperseded = "SUPERSEDED"
	RefActive         = "ACTIVE"
	RefUnbound        = "UNBOUND"
)

// 追溯关系种类；公开 kind 只按固定 Schema 投影，不新增枚举。
const (
	KindTask       = "TASK"
	KindApproval   = "APPROVAL"
	KindCommit     = "COMMIT"
	KindPR         = "PR"
	KindCheck      = "CHECK"
	KindTest       = "TEST"
	KindArtifact   = "ARTIFACT"
	KindAcceptance = "ACCEPTANCE"
)

// 完备性与影响分类；UNCONFIRMED 不表示无影响。
const (
	CompletenessNotReady   = "NOT_READY"
	CompletenessIncomplete = "INCOMPLETE"
	CompletenessComplete   = "COMPLETE"
	ImpactModify           = "MODIFY"
	ImpactRegression       = "REGRESSION"
	ImpactUnconfirmed      = "UNCONFIRMED"
)

var evidenceKinds = map[string]bool{
	KindCommit: true, KindPR: true, KindCheck: true,
	KindTest: true, KindArtifact: true, KindAcceptance: true,
}

var relationKinds = map[string]bool{
	KindTask: true, KindApproval: true, KindCommit: true, KindPR: true,
	KindCheck: true, KindTest: true, KindArtifact: true, KindAcceptance: true,
}

// IsRelationKind 判定八类关系，不额外冻结正式 API 枚举。
func IsRelationKind(kind string) bool { return relationKinds[kind] }

// IsEvidenceKind 判定证据类关系；证据类必须有可读不可变 Ref。
func IsEvidenceKind(kind string) bool { return evidenceKinds[kind] }

// IsDeliveryKind 判定需要交付轮次的事件类别。
func IsDeliveryKind(kind string) bool { return evidenceKinds[kind] }

// PublicKind 把私有关系投影到公开固定 kind；非测试类 CHECK 不生成证据。
func PublicKind(kind string, testFact bool) string {
	switch kind {
	case KindCommit:
		return "COMMIT"
	case KindPR:
		return "REVIEW"
	case KindCheck, KindTest:
		if testFact {
			return "TEST"
		}
		return ""
	case KindAcceptance:
		return "ACCEPTANCE"
	case KindArtifact:
		return "ARTIFACT"
	default:
		return ""
	}
}

// SpecBinding 是确切需求版本与关系修订的不可变规格绑定。
type SpecBinding struct {
	Scope               contract.Scope
	ID                  string
	RequirementID       string
	VersionID           string
	RequirementRevision int64
	TaskID              string
	SpecRef             string
	DesignRef           string
	TasksRef            string
	EvidenceRefs        []string
	PrimaryServiceRef   string
	RepositoryID        string
	BaselineCommit      string
	Paths               []string
	ReviewScopeRef      string
	Digest              string
	State               string
}

// TraceRelation 是源事件去重的追溯关系引用，不写任务或审批状态。
type TraceRelation struct {
	Scope         contract.Scope
	SourceEventID string
	RequirementID string
	BindingID     string
	VersionID     string
	TaskID        string
	DeliveryRound int64
	AttemptID     string
	Kind          string
	RelationRef   string
	EvidenceRef   string
	Digest        string
	OccurredAt    string
	Historical    bool
	TestFact      bool
}

// ProjectCodeRef 是获准 CODE 关系引用与允许范围，不是项目域权威关系。
type ProjectCodeRef struct {
	Scope            contract.Scope
	ProjectID        string
	CodeResourceRef  string
	RelationRef      string
	RelationRevision int64
	AllowedPaths     []string
	Digest           string
	State            string
}

// AnalysisEvidenceRef 是隔离工作区按需代码理解的必要引用，不保存源码索引。
type AnalysisEvidenceRef struct {
	Scope         contract.Scope
	ID            string
	SourceEventID string
	RequirementID string
	BindingID     string
	TaskID        string
	AttemptID     string
	DesktopRound  string
	RepositoryID  string
	CommitSHA     string
	PathScope     []string
	ProfileRef    string
	SnapshotRef   string
	ArtifactRef   string
	ImpactClass   string
	Digest        string
}
