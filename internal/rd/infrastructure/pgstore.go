package infrastructure

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

// PGStore 是 rd_collaboration 单库的真实仓储；只引用评审稿的 5 张表。
// 不建跨库外键、索引运行中心表或成果字节副本。
type PGStore struct{ db *sql.DB }

// NewPGStore 由组合根注入独立连接，与项目库无共享写角色。
func NewPGStore(db *sql.DB) *PGStore { return &PGStore{db: db} }

func (s *PGStore) exec(query string, args ...any) error {
	if _, err := s.db.Exec(query, args...); err != nil {
		return specconst.Fail(specconst.DatabaseDown, err)
	}
	return nil
}

func marshal(value any) []byte {
	body, _ := json.Marshal(value)
	return body
}

// Binding 按确切需求与绑定 ID 读取，不按名称或最新时间猜测。
func (s *PGStore) Binding(scope contract.Scope, reqID, id string) (domain.SpecBinding, bool) {
	var b domain.SpecBinding
	var paths, evidence []byte
	query := `SELECT requirement_version_id, requirement_revision, task_id, spec_ref, design_ref,
		tasks_ref, evidence_refs, primary_service_ref, repository_id, baseline_commit, paths,
		review_scope_ref, binding_digest, state FROM rd_collaboration.spec_binding
		WHERE environment_ref=$1 AND tenant_id=$2 AND requirement_id=$3 AND binding_id=$4`
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, reqID, id).
		Scan(&b.VersionID, &b.RequirementRevision, &b.TaskID, &b.SpecRef, &b.DesignRef,
			&b.TasksRef, &evidence, &b.PrimaryServiceRef, &b.RepositoryID, &b.BaselineCommit,
			&paths, &b.ReviewScopeRef, &b.Digest, &b.State) != nil {
		return domain.SpecBinding{}, false
	}
	b.Scope, b.ID, b.RequirementID = scope, id, reqID
	_ = json.Unmarshal(paths, &b.Paths)
	_ = json.Unmarshal(evidence, &b.EvidenceRefs)
	return b, true
}

// Bindings 列出同一需求下的绑定历史，供唯一 ACTIVE 与 SUPERSEDED 判定。
func (s *PGStore) Bindings(scope contract.Scope, reqID string) []domain.SpecBinding {
	rows, err := s.db.Query(`SELECT binding_id FROM rd_collaboration.spec_binding
		WHERE environment_ref=$1 AND tenant_id=$2 AND requirement_id=$3`,
		scope.Environment, scope.Tenant, reqID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]domain.SpecBinding, 0)
	var id string
	for rows.Next() {
		if rows.Scan(&id) != nil {
			continue
		}
		if binding, ok := s.Binding(scope, reqID, id); ok {
			result = append(result, binding)
		}
	}
	return result
}

// PutBinding 写入不可变绑定或同事务内的 SUPERSEDED 状态迁移。
func (s *PGStore) PutBinding(b domain.SpecBinding) error {
	query := `INSERT INTO rd_collaboration.spec_binding
		(environment_ref, tenant_id, requirement_id, binding_id, requirement_version_id,
		requirement_revision, task_id, spec_ref, design_ref, tasks_ref, evidence_refs,
		primary_service_ref, repository_id, baseline_commit, paths, review_scope_ref,
		binding_digest, state) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (environment_ref, tenant_id, requirement_id, binding_id) DO UPDATE
		SET state=EXCLUDED.state`
	var evidence any
	if len(b.EvidenceRefs) > 0 {
		evidence = marshal(b.EvidenceRefs)
	}
	return s.exec(query, b.Scope.Environment, b.Scope.Tenant, b.RequirementID, b.ID,
		b.VersionID, b.RequirementRevision, b.TaskID, b.SpecRef, b.DesignRef, b.TasksRef,
		evidence, b.PrimaryServiceRef, b.RepositoryID, b.BaselineCommit, marshal(b.Paths),
		b.ReviewScopeRef, b.Digest, b.State)
}

// Relation 按可信源事件标识读取去重坐标。
func (s *PGStore) Relation(scope contract.Scope, eventID string) (domain.TraceRelation, bool) {
	var r domain.TraceRelation
	query := `SELECT source_event_id, requirement_id, binding_id, requirement_version_id, task_id,
		delivery_round, attempt_id, relation_kind, relation_ref, evidence_ref, relation_digest,
		occurred_at, recorded_at FROM rd_collaboration.trace_relation
		WHERE environment_ref=$1 AND tenant_id=$2 AND source_event_id=$3`
	var round sql.NullInt64
	var attempt, evidence sql.NullString
	var recordedAt string
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, eventID).
		Scan(&r.SourceEventID, &r.RequirementID, &r.BindingID, &r.VersionID, &r.TaskID,
			&round, &attempt, &r.Kind, &r.RelationRef, &evidence, &r.Digest,
			&r.OccurredAt, &recordedAt) != nil {
		return domain.TraceRelation{}, false
	}
	r.DeliveryRound, r.AttemptID, r.EvidenceRef = round.Int64, attempt.String, evidence.String
	r.Scope = scope
	return r, true
}

// Relations 列出同一需求下的追溯关系；occurred_at 不作排序裁决依据。
func (s *PGStore) Relations(scope contract.Scope, reqID string) []domain.TraceRelation {
	rows, err := s.db.Query(`SELECT source_event_id FROM rd_collaboration.trace_relation
		WHERE environment_ref=$1 AND tenant_id=$2 AND requirement_id=$3`,
		scope.Environment, scope.Tenant, reqID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	result := make([]domain.TraceRelation, 0)
	var id string
	for rows.Next() {
		if rows.Scan(&id) != nil {
			continue
		}
		if relation, ok := s.Relation(scope, id); ok {
			result = append(result, relation)
		}
	}
	return result
}

// PutRelation 写入源事件去重后的追溯关系引用，不写任务或审批状态。
func (s *PGStore) PutRelation(r domain.TraceRelation) error {
	query := `INSERT INTO rd_collaboration.trace_relation
		(environment_ref, tenant_id, source_event_id, requirement_id, binding_id,
		requirement_version_id, task_id, delivery_round, attempt_id, relation_kind,
		relation_ref, evidence_ref, relation_digest, occurred_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`
	var round, attempt, evidence any
	if r.DeliveryRound > 0 {
		round = r.DeliveryRound
	}
	if r.AttemptID != "" {
		attempt = r.AttemptID
	}
	if r.EvidenceRef != "" {
		evidence = r.EvidenceRef
	}
	return s.exec(query, r.Scope.Environment, r.Scope.Tenant, r.SourceEventID,
		r.RequirementID, r.BindingID, r.VersionID, r.TaskID, round, attempt, r.Kind,
		r.RelationRef, evidence, r.Digest, r.OccurredAt)
}

// CodeRef 读取获准 CODE 关系引用态，不是项目域权威关系。
func (s *PGStore) CodeRef(scope contract.Scope, projectID, codeRef string) (domain.ProjectCodeRef, bool) {
	var ref domain.ProjectCodeRef
	var paths []byte
	query := `SELECT relation_ref, relation_revision, allowed_paths, binding_digest, state
		FROM rd_collaboration.project_code WHERE environment_ref=$1 AND tenant_id=$2
		AND project_id=$3 AND code_resource_id=$4`
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, projectID, codeRef).
		Scan(&ref.RelationRef, &ref.RelationRevision, &paths, &ref.Digest, &ref.State) != nil {
		return domain.ProjectCodeRef{}, false
	}
	ref.Scope, ref.ProjectID, ref.CodeResourceRef = scope, projectID, codeRef
	_ = json.Unmarshal(paths, &ref.AllowedPaths)
	return ref, true
}

// PutCodeRef 只写入关系引用、允许范围与修订，不授予源 ACL。
func (s *PGStore) PutCodeRef(ref domain.ProjectCodeRef) error {
	query := `INSERT INTO rd_collaboration.project_code
		(environment_ref, tenant_id, project_id, code_resource_id, relation_ref,
		relation_revision, allowed_paths, binding_digest, state)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (environment_ref, tenant_id, project_id, code_resource_id) DO UPDATE
		SET relation_revision=EXCLUDED.relation_revision, state=EXCLUDED.state`
	return s.exec(query, ref.Scope.Environment, ref.Scope.Tenant, ref.ProjectID,
		ref.CodeResourceRef, ref.RelationRef, ref.RelationRevision,
		marshal(ref.AllowedPaths), ref.Digest, ref.State)
}

// EvidenceRef 读取按需代码理解证据引用，不保存源码或索引。
func (s *PGStore) EvidenceRef(scope contract.Scope, id string) (domain.AnalysisEvidenceRef, bool) {
	var ref domain.AnalysisEvidenceRef
	var paths []byte
	query := `SELECT source_event_id, requirement_id, binding_id, task_id, attempt_id,
		desktop_round, repository_id, commit_sha, path_scope, profile_ref,
		worktree_snapshot_ref, artifact_ref, impact_class, digest
		FROM rd_collaboration.analysis_evidence_ref WHERE environment_ref=$1
		AND tenant_id=$2 AND evidence_id=$3`
	var task, attempt, round, snapshot sql.NullString
	if s.db.QueryRow(query, scope.Environment, scope.Tenant, id).
		Scan(&ref.SourceEventID, &ref.RequirementID, &ref.BindingID, &task, &attempt,
			&round, &ref.RepositoryID, &ref.CommitSHA, &paths, &ref.ProfileRef,
			&snapshot, &ref.ArtifactRef, &ref.ImpactClass, &ref.Digest) != nil {
		return domain.AnalysisEvidenceRef{}, false
	}
	ref.Scope, ref.ID = scope, id
	ref.TaskID, ref.AttemptID = task.String, attempt.String
	ref.DesktopRound, ref.SnapshotRef = round.String, snapshot.String
	_ = json.Unmarshal(paths, &ref.PathScope)
	return ref, true
}

// PutEvidenceRef 写入必要引用；工作区临时索引由执行侧回收，不落本库。
func (s *PGStore) PutEvidenceRef(ref domain.AnalysisEvidenceRef) error {
	query := `INSERT INTO rd_collaboration.analysis_evidence_ref
		(environment_ref, tenant_id, source_event_id, evidence_id, requirement_id, binding_id,
		task_id, attempt_id, desktop_round, repository_id, commit_sha, path_scope,
		profile_ref, worktree_snapshot_ref, artifact_ref, impact_class, digest, occurred_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,now())`
	optional := func(value string) any {
		if value == "" {
			return nil
		}
		return value
	}
	return s.exec(query, ref.Scope.Environment, ref.Scope.Tenant, ref.SourceEventID,
		ref.ID, ref.RequirementID, ref.BindingID, optional(ref.TaskID), optional(ref.AttemptID),
		optional(ref.DesktopRound), ref.RepositoryID, ref.CommitSHA, marshal(ref.PathScope),
		ref.ProfileRef, optional(ref.SnapshotRef), ref.ArtifactRef, ref.ImpactClass, ref.Digest)
}

// LookupOperation 按完整键域读取本域持久命令回执。
func (s *PGStore) LookupOperation(domainKey string) (contract.OperationRecord, bool) {
	var record contract.OperationRecord
	var receipt []byte
	query := `SELECT operation_id, kind, state, actor_ref, idempotency_key, request_digest,
		receipt, audit_intent, trace_ref FROM rd_collaboration.rd_operation
		WHERE environment_ref=$1 AND tenant_id=$2 AND operation_id=$3`
	parts := strings.Split(domainKey, "/")
	if len(parts) < 3 {
		return contract.OperationRecord{}, false
	}
	if s.db.QueryRow(query, parts[0], parts[1], domainKey).
		Scan(&record.Key, &record.Kind, &record.State, &record.Actor, &record.Key,
			&record.Digest, &receipt, &record.AuditIntent, &record.TraceRef) != nil {
		return contract.OperationRecord{}, false
	}
	_ = json.Unmarshal(receipt, &record.Data)
	record.Scope = parts[0] + "/" + parts[1]
	return record, true
}

// PutOperation 原子登记命令状态、摘要、回执与最小审计意图。
func (s *PGStore) PutOperation(record contract.OperationRecord) error {
	kind := record.Kind
	if !allowedKind(kind) {
		kind = "RECOVERY_INTENT"
	}
	parts := strings.Split(record.Scope, "/")
	if len(parts) < 2 {
		return specconst.New(specconst.Invalid)
	}
	query := `INSERT INTO rd_collaboration.rd_operation
		(environment_ref, tenant_id, operation_id, kind, state, requirement_id, actor_ref,
		idempotency_key, request_digest, receipt, audit_intent, trace_ref)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (environment_ref, tenant_id, operation_id) DO UPDATE
		SET state=EXCLUDED.state, receipt=EXCLUDED.receipt, updated_at=now()`
	return s.exec(query, parts[0], parts[1], record.Key, kind, record.State,
		nullableText(record.AuditIntent), record.Actor, record.Key, record.Digest,
		marshal(record.Data), record.AuditIntent, record.TraceRef)
}

// allowedKind 与 ck_rd_operation_kind 的 5 个取值保持一致。
func allowedKind(kind string) bool {
	for _, candidate := range []string{"SPEC_BINDING_CREATE", "TRACE_RELATION_RECORD",
		"PROJECT_CODE_REF", "EVIDENCE_REF_RECORD", "RECOVERY_INTENT"} {
		if candidate == kind {
			return true
		}
	}
	return false
}

func nullableText(value string) any {
	if value == "" {
		return nil
	}
	return value
}
