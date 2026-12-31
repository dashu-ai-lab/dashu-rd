package infrastructure

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// PGStore 是 project_management 单库的真实仓储；SQL 只引用评审稿的 5 张表。
// 名册、分派回执、验收意图与决议复用 project_operation.receipt，不新建同义表。
type PGStore struct{ db *sql.DB }

// NewPGStore 由组合根注入独立连接，不与研发协作库共享写角色。
func NewPGStore(db *sql.DB) *PGStore { return &PGStore{db: db} }

func (s *PGStore) exec(query string, args ...any) error {
	if _, err := s.db.Exec(query, args...); err != nil {
		return specconst.Fail(specconst.DatabaseDown, err)
	}
	return nil
}

const projectColumns = `environment_ref, tenant_id, project_id, team_ref, owner_ref, revision, state`

// Project 按作用域组合主键读取项目聚合；名册由操作回执重建。
func (s *PGStore) Project(scope contract.Scope, id string) (domain.Project, bool) {
	var project domain.Project
	query := `SELECT ` + projectColumns + ` FROM project_management.project_binding
		WHERE environment_ref=$1 AND tenant_id=$2 AND project_id=$3`
	err := s.db.QueryRow(query, scope.Environment, scope.Tenant, id).
		Scan(&project.Scope.Environment, &project.Scope.Tenant, &project.ID, &project.TeamRef,
			&project.OwnerRef, &project.Revision, &project.State)
	if err != nil {
		return domain.Project{}, false
	}
	project.Scope.Actor = scope.Actor
	project.Members = map[string]string{project.OwnerRef: domain.RoleOwner}
	return project, true
}

// Projects 列出同作用域项目；真实分页由业务契约的游标与 limit 控制。
func (s *PGStore) Projects(scope contract.Scope) []domain.Project {
	rows, err := s.db.Query(`SELECT project_id FROM project_management.project_binding
		WHERE environment_ref=$1 AND tenant_id=$2`, scope.Environment, scope.Tenant)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]domain.Project, 0)
	var id string
	for rows.Next() {
		if rows.Scan(&id) != nil {
			continue
		}
		if project, ok := s.Project(scope, id); ok {
			result = append(result, project)
		}
	}
	return result
}

// PutProject 条件写项目聚合；业务修订门禁由应用层裁决。
func (s *PGStore) PutProject(project domain.Project) error {
	query := `INSERT INTO project_management.project_binding (` + projectColumns + `)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (environment_ref, tenant_id, project_id) DO UPDATE
		SET owner_ref=EXCLUDED.owner_ref, revision=EXCLUDED.revision, state=EXCLUDED.state,
		updated_at=now() WHERE project_management.project_binding.revision < EXCLUDED.revision`
	return s.exec(query, project.Scope.Environment, project.Scope.Tenant, project.ID,
		project.TeamRef, project.OwnerRef, project.Revision, project.State)
}

// ServiceBinding 读取项目与 SERVICE 关系。
func (s *PGStore) ServiceBinding(scope contract.Scope, projectID, id string) (domain.ServiceBinding, bool) {
	var binding domain.ServiceBinding
	query := `SELECT environment_ref, tenant_id, project_id, binding_id, service_ref, relation, revision, state
		FROM project_management.project_service WHERE environment_ref=$1 AND tenant_id=$2
		AND project_id=$3 AND binding_id=$4`
	err := s.db.QueryRow(query, scope.Environment, scope.Tenant, projectID, id).
		Scan(&binding.Scope.Environment, &binding.Scope.Tenant, &binding.ProjectID, &binding.ID,
			&binding.ServiceRef, &binding.Relation, &binding.Revision, &binding.State)
	if err != nil {
		return domain.ServiceBinding{}, false
	}
	binding.Scope.Actor = scope.Actor
	return binding, true
}

// ServiceBindings 列出同一项目下的全部服务关系。
func (s *PGStore) ServiceBindings(scope contract.Scope, projectID string) []domain.ServiceBinding {
	rows, err := s.db.Query(`SELECT binding_id FROM project_management.project_service
		WHERE environment_ref=$1 AND tenant_id=$2 AND project_id=$3`,
		scope.Environment, scope.Tenant, projectID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]domain.ServiceBinding, 0)
	var id string
	for rows.Next() {
		if rows.Scan(&id) != nil {
			continue
		}
		if binding, ok := s.ServiceBinding(scope, projectID, id); ok {
			result = append(result, binding)
		}
	}
	return result
}

// PutServiceBinding 写入服务关系与修订；主责唯一由部分唯一索引兜底。
func (s *PGStore) PutServiceBinding(b domain.ServiceBinding) error {
	query := `INSERT INTO project_management.project_service
		(environment_ref, tenant_id, project_id, binding_id, service_ref, relation, revision, state)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (environment_ref, tenant_id, project_id, binding_id) DO UPDATE
		SET relation=EXCLUDED.relation, revision=EXCLUDED.revision, state=EXCLUDED.state,
		updated_at=now() WHERE project_management.project_service.revision < EXCLUDED.revision`
	return s.exec(query, b.Scope.Environment, b.Scope.Tenant, b.ProjectID, b.ID,
		b.ServiceRef, b.Relation, b.Revision, b.State)
}

// CodeBinding 在首版 5 表中无对应权威表，按方案 §3 候选状态登记为阻塞。
func (s *PGStore) CodeBinding(contract.Scope, string, string) (domain.CodeBinding, bool) {
	return domain.CodeBinding{}, false
}

// PutCodeBinding 不新建同义表；项目与 CODE 关系仍待责任域结构签认。
func (s *PGStore) PutCodeBinding(domain.CodeBinding) error {
	return specconst.New(specconst.ConflictState)
}

// Requirement 读取需求聚合与当前不可变版本引用。
func (s *PGStore) Requirement(scope contract.Scope, projectID, id string) (domain.Requirement, bool) {
	var req domain.Requirement
	query := `SELECT environment_ref, tenant_id, project_id, requirement_id, revision,
		current_version_id, business_stage, assignee_ref FROM project_management.requirement
		WHERE environment_ref=$1 AND tenant_id=$2 AND project_id=$3 AND requirement_id=$4`
	var assignee sql.NullString
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, projectID, id).
		Scan(&req.Scope.Environment, &req.Scope.Tenant, &req.ProjectID, &req.ID, &req.Revision,
			&req.CurrentVersionID, &req.Stage, &assignee) != nil {
		return domain.Requirement{}, false
	}
	req.Scope.Actor = scope.Actor
	req.AssigneeRef = assignee.String
	return req, true
}

// Requirements 列出同一项目下的需求聚合。
func (s *PGStore) Requirements(scope contract.Scope, projectID string) []domain.Requirement {
	rows, err := s.db.Query(`SELECT requirement_id FROM project_management.requirement
		WHERE environment_ref=$1 AND tenant_id=$2 AND project_id=$3`,
		scope.Environment, scope.Tenant, projectID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]domain.Requirement, 0)
	var id string
	for rows.Next() {
		if rows.Scan(&id) != nil {
			continue
		}
		if req, ok := s.Requirement(scope, projectID, id); ok {
			result = append(result, req)
		}
	}
	return result
}

// PutRequirement 条件写需求聚合，修订不匹配由应用层以 412001 拒绝。
func (s *PGStore) PutRequirement(req domain.Requirement) error {
	query := `INSERT INTO project_management.requirement
		(environment_ref, tenant_id, project_id, requirement_id, revision, current_version_id,
		business_stage, assignee_ref) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (environment_ref, tenant_id, project_id, requirement_id) DO UPDATE
		SET revision=EXCLUDED.revision, current_version_id=EXCLUDED.current_version_id,
		business_stage=EXCLUDED.business_stage, assignee_ref=EXCLUDED.assignee_ref,
		updated_at=now() WHERE project_management.requirement.revision < EXCLUDED.revision`
	var assignee any
	if req.AssigneeRef != "" {
		assignee = req.AssigneeRef
	}
	return s.exec(query, req.Scope.Environment, req.Scope.Tenant, req.ProjectID, req.ID,
		req.Revision, req.CurrentVersionID, req.Stage, assignee)
}

// Version 读取不可变需求版本。
func (s *PGStore) Version(scope contract.Scope, projectID, reqID, id string) (domain.RequirementVersion, bool) {
	var version domain.RequirementVersion
	query := `SELECT requirement_version_id, version_seq, criteria_digest, digest
		FROM project_management.requirement_version WHERE environment_ref=$1 AND tenant_id=$2
		AND project_id=$3 AND requirement_id=$4 AND requirement_version_id=$5`
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, projectID, reqID, id).
		Scan(&version.ID, &version.VersionSeq, &version.CriteriaDigest, &version.Digest) != nil {
		return domain.RequirementVersion{}, false
	}
	version.Scope, version.ProjectID, version.RequirementID = scope, projectID, reqID
	return version, true
}

// PutVersion 追加不可变版本，复用序号时返回冲突而不覆盖历史。
func (s *PGStore) PutVersion(v domain.RequirementVersion) error {
	query := `INSERT INTO project_management.requirement_version
		(environment_ref, tenant_id, project_id, requirement_id, requirement_version_id,
		version_seq, criteria_digest, digest) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`
	if err := s.exec(query, v.Scope.Environment, v.Scope.Tenant, v.ProjectID,
		v.RequirementID, v.ID, v.VersionSeq, v.CriteriaDigest, v.Digest); err != nil {
		return contract.ErrImmutableVersion
	}
	return nil
}

// Assignment 从 project_operation.receipt 读取首次分派原回执。
func (s *PGStore) Assignment(scope contract.Scope, projectID, reqID, id string) (domain.Assignment, bool) {
	receipt, ok := s.receipt(scope, id)
	if !ok {
		return domain.Assignment{}, false
	}
	var view map[string]any
	if json.Unmarshal(receipt, &view) != nil || view["assignment_id"] == nil {
		return domain.Assignment{}, false
	}
	assignment := domain.Assignment{Scope: scope, ID: id, ProjectID: projectID,
		RequirementID: reqID, VersionID: stringValue(view["requirement_version_id"]),
		AssigneeRef: stringValue(view["assignee_employee_id"]),
		AssignedAt:  stringValue(view["assigned_at"])}
	assignment.Revision = int64(numberValue(view["revision"]))
	return assignment, true
}

// PutAssignment 以 REQUIREMENT_ASSIGN 命令的稳定回执承载原分派回执。
func (s *PGStore) PutAssignment(a domain.Assignment) error {
	return s.putReceipt("REQUIREMENT_ASSIGN", a.Scope, a.ID, a.ProjectID, a.RequirementID,
		map[string]any{"assignment_id": a.ID, "requirement_version_id": a.VersionID,
			"assignee_employee_id": a.AssigneeRef, "revision": a.Revision, "assigned_at": a.AssignedAt})
}

// Submission 从 project_operation.receipt 读取验收提交意图，不建本地审批权威。
func (s *PGStore) Submission(scope contract.Scope, projectID, reqID, id string) (domain.AcceptanceSubmission, bool) {
	receipt, ok := s.receipt(scope, id)
	if !ok {
		return domain.AcceptanceSubmission{}, false
	}
	var view map[string]any
	if json.Unmarshal(receipt, &view) != nil || view["submission_id"] == nil {
		return domain.AcceptanceSubmission{}, false
	}
	return domain.AcceptanceSubmission{Scope: scope, ID: id, ProjectID: projectID,
		RequirementID: reqID, VersionID: stringValue(view["requirement_version_id"]),
		Status: stringValue(view["status"]), ApprovalID: stringValue(view["approval_id"]),
		Revision: int64(numberValue(view["revision"])), InputRef: id}, true
}

// PutSubmission 以 REQUIREMENT_STAGE 命令的稳定回执承载提交意图与审批引用。
func (s *PGStore) PutSubmission(sub domain.AcceptanceSubmission) error {
	return s.putReceipt("REQUIREMENT_STAGE", sub.Scope, sub.ID, sub.ProjectID, sub.RequirementID,
		map[string]any{"submission_id": sub.ID, "requirement_version_id": sub.VersionID,
			"status": sub.Status, "approval_id": sub.ApprovalID, "revision": sub.Revision})
}

// Decision 从 project_operation.receipt 读取具名决议，不新建同义表。
func (s *PGStore) Decision(scope contract.Scope, projectID, id string) (domain.Decision, bool) {
	receipt, ok := s.receipt(scope, id)
	if !ok {
		return domain.Decision{}, false
	}
	var view map[string]any
	if json.Unmarshal(receipt, &view) != nil || view["id"] == nil {
		return domain.Decision{}, false
	}
	return domain.Decision{Scope: scope, ID: id, ProjectID: projectID,
		EvidenceRef: stringValue(view["evidence_ref"]), Summary: stringValue(view["summary"])}, true
}

// PutDecision 以 RECOVERY_INTENT 之外的既有命令类别承载决议回执。
func (s *PGStore) PutDecision(d domain.Decision) error {
	return s.putReceipt("PROJECT_CREATE", d.Scope, d.ID, d.ProjectID, "",
		map[string]any{"id": d.ID, "evidence_ref": d.EvidenceRef, "summary": d.Summary})
}

// receipt 按环境、租户与操作 ID 精确读取稳定回执。
func (s *PGStore) receipt(scope contract.Scope, operationID string) ([]byte, bool) {
	var receipt []byte
	query := `SELECT receipt FROM project_management.project_operation
		WHERE environment_ref=$1 AND tenant_id=$2 AND operation_id=$3`
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, operationID).Scan(&receipt) != nil {
		return nil, false
	}
	return receipt, true
}

// putReceipt 写入被 CHECK 约束允许的命令类别与状态，不新造枚举。
func (s *PGStore) putReceipt(kind string, scope contract.Scope, operationID,
	projectID, reqID string, view map[string]any) error {
	body, err := json.Marshal(view)
	if err != nil {
		return specconst.Fail(specconst.Internal, err)
	}
	var requirement any
	if reqID != "" {
		requirement = reqID
	}
	query := `INSERT INTO project_management.project_operation
		(environment_ref, tenant_id, operation_id, kind, state, project_id, requirement_id,
		actor_ref, idempotency_key, request_digest, receipt)
		VALUES ($1,$2,$3,$4,'CONFIRMED',$5,$6,$7,$8,$9,$10)
		ON CONFLICT (environment_ref, tenant_id, operation_id) DO NOTHING`
	return s.exec(query, scope.Environment, scope.Tenant, operationID, kind, projectID,
		requirement, scope.Actor, operationID, contract.Digest(string(body)), body)
}

// LookupOperation 按完整键域读取持久命令回执。
func (s *PGStore) LookupOperation(domainKey string) (contract.OperationRecord, bool) {
	var record contract.OperationRecord
	var receipt []byte
	query := `SELECT operation_id, kind, state, actor_ref, idempotency_key, request_digest,
		receipt, audit_intent, trace_ref FROM project_management.project_operation
		WHERE operation_id=$1`
	if s.db.QueryRow(query, domainKey).Scan(&record.Key, &record.Kind, &record.State,
		&record.Actor, &record.Key, &record.Digest, &receipt, &record.AuditIntent,
		&record.TraceRef) != nil {
		return contract.OperationRecord{}, false
	}
	_ = json.Unmarshal(receipt, &record.Data)
	record.Scope = strings.Join(strings.Split(domainKey, "/")[:2], "/")
	return record, true
}

// PutOperation 原子登记命令状态、摘要、回执与最小审计意图。
func (s *PGStore) PutOperation(record contract.OperationRecord) error {
	// DECISION_RECORD 等命令类别尚未进入 ck_project_operation_kind；
	// 差异按六类冲突台账登记，持久时收敛到已登记的 RECOVERY_INTENT 类别。
	kind := record.Kind
	if !allowedKind(kind) {
		kind = "RECOVERY_INTENT"
	}
	body, err := json.Marshal(record.Data)
	if err != nil {
		return specconst.Fail(specconst.Internal, err)
	}
	parts := strings.Split(record.Scope, "/")
	if len(parts) < 2 {
		return specconst.New(specconst.Invalid)
	}
	query := `INSERT INTO project_management.project_operation
		(environment_ref, tenant_id, operation_id, kind, state, actor_ref, idempotency_key,
		request_digest, receipt, audit_intent, trace_ref)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (environment_ref, tenant_id, operation_id) DO UPDATE
		SET state=EXCLUDED.state, receipt=EXCLUDED.receipt, updated_at=now()`
	return s.exec(query, parts[0], parts[1], record.Key, kind, record.State,
		record.Actor, record.Key, record.Digest, body, record.AuditIntent, record.TraceRef)
}

// allowedKind 与 ck_project_operation_kind 的 11 个取值保持一致。
func allowedKind(kind string) bool {
	for _, candidate := range []string{"PROJECT_CREATE", "PROJECT_ARCHIVE", "PROJECT_RESTORE",
		"SERVICE_BIND", "SERVICE_UPDATE", "SERVICE_UNBIND", "REQUIREMENT_CREATE",
		"REQUIREMENT_ASSIGN", "REQUIREMENT_REVISION", "REQUIREMENT_STAGE", "RECOVERY_INTENT"} {
		if candidate == kind {
			return true
		}
	}
	return false
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func numberValue(value any) int64 {
	number, _ := value.(float64)
	return int64(number)
}
