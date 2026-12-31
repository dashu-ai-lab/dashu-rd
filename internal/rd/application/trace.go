package application

import (
	"sort"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

// TraceInput 是获准权威服务登记的追溯关系，来源从可信认证取得。
type TraceInput struct {
	SourceEventID string `json:"source_event_id"`
	VersionID     string `json:"requirement_version_id"`
	BindingID     string `json:"binding_id"`
	TaskID        string `json:"task_id"`
	DeliveryRound int64  `json:"delivery_round,omitempty"`
	AttemptID     string `json:"attempt_id,omitempty"`
	Relation      struct {
		Kind        string `json:"kind"`
		Ref         string `json:"ref"`
		EvidenceRef string `json:"evidence_ref,omitempty"`
		CommitSHA   string `json:"commit_sha,omitempty"`
		TestFact    bool   `json:"test_fact,omitempty"`
	} `json:"relation"`
	OccurredAt string `json:"occurred_at"`
}

// executionKinds 要求 attempt_id；非执行事件为 null。
var executionKinds = map[string]bool{
	domain.KindCommit: true, domain.KindCheck: true,
	domain.KindTest: true, domain.KindArtifact: true,
}

// RecordTraceRelation 按 source_event_id 去重，同源异参 409002，未知写按原请求重放。
func (s *Service) RecordTraceRelation(scope contract.Scope, projectID, reqID string,
	input TraceInput) (contract.Result, error) {
	if err := s.validateTraceInput(scope, reqID, input); err != nil {
		return contract.Result{}, err
	}
	digest := contract.Digest(input.SourceEventID, input.VersionID, input.BindingID, input.TaskID,
		itoa(input.DeliveryRound), input.AttemptID, input.Relation.Kind, input.Relation.Ref,
		input.Relation.EvidenceRef, input.Relation.CommitSHA)
	cmd := command(scope, KindTraceRelation, input.SourceEventID, reqID, digest)
	return s.execute(cmd, func() (contract.Result, error) {
		fact, err := s.deps.Project.CurrentFact(scope, projectID, reqID)
		if err != nil {
			return contract.Result{}, err
		}
		binding, ok := s.deps.Repository.Binding(scope, reqID, input.BindingID)
		if !ok || binding.State != domain.BindingActive {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		if existing, found := s.deps.Repository.Relation(scope, input.SourceEventID); found {
			if existing.Digest != digest {
				return contract.Result{}, specconst.New(specconst.KeyMismatch)
			}
			return contract.Result{Status: contract.StatusOK, Data: relationView(existing)}, nil
		}
		relation := domain.TraceRelation{Scope: scope, SourceEventID: input.SourceEventID,
			RequirementID: reqID, BindingID: input.BindingID, VersionID: input.VersionID,
			TaskID: input.TaskID, DeliveryRound: input.DeliveryRound, AttemptID: input.AttemptID,
			Kind: input.Relation.Kind, RelationRef: input.Relation.Ref,
			EvidenceRef: input.Relation.EvidenceRef, Digest: digest,
			OccurredAt: input.OccurredAt, TestFact: input.Relation.TestFact,
			Historical: fact.VersionID != input.VersionID}
		if err := s.validateExternal(scope, binding, input, relation); err != nil {
			return contract.Result{}, err
		}
		if err := s.deps.Repository.PutRelation(relation); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, Data: relationView(relation)}, nil
	})
}

// validateTraceInput 校验种类、轮次、代次、证据引用与源事件标识。
func (s *Service) validateTraceInput(scope contract.Scope, reqID string, input TraceInput) error {
	if err := contract.ValidateID(input.SourceEventID); err != nil {
		return err
	}
	if err := contract.ValidateID(input.VersionID); err != nil {
		return err
	}
	if err := contract.ValidateID(input.BindingID); err != nil {
		return err
	}
	if err := contract.ValidateID(input.TaskID); err != nil {
		return err
	}
	if err := contract.ValidateID(reqID); err != nil {
		return err
	}
	if !domain.IsRelationKind(input.Relation.Kind) || input.Relation.Ref == "" || input.OccurredAt == "" {
		return specconst.New(specconst.Invalid)
	}
	if domain.IsDeliveryKind(input.Relation.Kind) && input.DeliveryRound < 1 {
		return specconst.New(specconst.Missing)
	}
	if !domain.IsDeliveryKind(input.Relation.Kind) && input.DeliveryRound != 0 {
		return specconst.New(specconst.Invalid)
	}
	if executionKinds[input.Relation.Kind] && input.AttemptID == "" {
		return specconst.New(specconst.Missing)
	}
	if domain.IsEvidenceKind(input.Relation.Kind) && input.Relation.EvidenceRef == "" {
		return specconst.New(specconst.Missing)
	}
	return nil
}

// validateExternal 交付 Commit/检查引用只认 Git 权威回读的完整对象 ID。
func (s *Service) validateExternal(scope contract.Scope, binding domain.SpecBinding,
	input TraceInput, relation domain.TraceRelation) error {
	if input.Relation.CommitSHA == "" {
		return nil
	}
	if err := contract.ValidateCommit(input.Relation.CommitSHA); err != nil {
		return err
	}
	confirmed, err := s.deps.Git.Confirm(scope, binding.RepositoryID, input.Relation.Ref,
		input.Relation.CommitSHA)
	if err != nil {
		return specconst.Wrap(err, specconst.DependencyDown)
	}
	if !confirmed {
		return specconst.New(specconst.ConflictState)
	}
	status, err := s.deps.Git.CheckStatus(scope, binding.RepositoryID, input.Relation.CommitSHA)
	if err != nil {
		return specconst.Wrap(err, specconst.DependencyDown)
	}
	if status == "UNKNOWN" && relation.Kind == domain.KindCheck {
		return specconst.New(specconst.DependencyDown)
	}
	return nil
}

func relationView(r domain.TraceRelation) map[string]any {
	return map[string]any{"source_event_id": r.SourceEventID, "relation": map[string]any{
		"kind": r.Kind, "ref": r.RelationRef}, "historical": r.Historical}
}

// TraceabilityQuery 是私有扩展查询；省略时依据项目与任务权威确定当前对象。
type TraceabilityQuery struct {
	VersionID     string
	BindingID     string
	DeliveryRound int64
	Separable     bool
}

// Traceability 聚合当前适用证据与完备性；权威未知失败关闭，不伪造 COMPLETE。
func (s *Service) Traceability(scope contract.Scope, projectID, reqID string,
	query TraceabilityQuery) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fact, err := s.deps.Project.CurrentFact(scope, projectID, reqID)
	if err != nil {
		return nil, err
	}
	if err := s.ambiguous(scope, reqID, query); err != nil {
		return nil, err
	}
	binding, hasBinding := s.activeBinding(scope, reqID, query, fact.VersionID)
	relations, err := s.visibleRelations(scope, reqID, query, query.Separable)
	if err != nil {
		return nil, err
	}
	required, err := s.deps.Policy.RequiredKinds(scope, reqID)
	if err != nil {
		return nil, specconst.Wrap(err, specconst.DependencyDown)
	}
	evidence, taskIDs, approvalIDs := project(relations)
	missing := missingKinds(required, relations)
	completeness := domain.CompletenessComplete
	if !hasBinding {
		completeness = domain.CompletenessNotReady
	} else if len(missing) > 0 {
		completeness = domain.CompletenessIncomplete
	}
	spec := any(nil)
	if hasBinding {
		spec = map[string]any{"id": binding.ID, "version_id": binding.VersionID,
			"digest": binding.Digest}
	}
	return map[string]any{"requirement_id": reqID, "requirement_version_id": fact.VersionID,
		"binding_id": nullable(binding.ID), "task_id": nullable(fact.MainTaskID),
		"delivery_round": nullableRound(query.DeliveryRound), "spec": spec,
		"evidence": evidence, "task_ids": taskIDs, "approval_ids": approvalIDs,
		"completeness": completeness, "missing_kinds": missing}, nil
}

// ambiguous 在私有扩展查询指向多个候选时返回 409001，不按时间挑对象。
func (s *Service) ambiguous(scope contract.Scope, reqID string, query TraceabilityQuery) error {
	if query.BindingID == "" {
		return nil
	}
	count := 0
	for _, binding := range s.deps.Repository.Bindings(scope, reqID) {
		if query.VersionID != "" && query.VersionID != binding.VersionID {
			continue
		}
		count++
	}
	if query.VersionID == "" && count > 1 {
		return specconst.New(specconst.ConflictState)
	}
	return nil
}

// activeBinding 只取 ACTIVE 绑定，旧绑定不能用于当前动作。
func (s *Service) activeBinding(scope contract.Scope, reqID string,
	query TraceabilityQuery, currentVersion string) (domain.SpecBinding, bool) {
	for _, binding := range s.deps.Repository.Bindings(scope, reqID) {
		if binding.State != domain.BindingActive || binding.VersionID != currentVersion {
			continue
		}
		if query.BindingID != "" && query.BindingID != binding.ID {
			continue
		}
		return binding, true
	}
	return domain.SpecBinding{}, false
}

// visibleRelations 过滤历史与无权证据；不能安全分割时整段拒绝。
func (s *Service) visibleRelations(scope contract.Scope, reqID string,
	query TraceabilityQuery, separable bool) ([]domain.TraceRelation, error) {
	result := make([]domain.TraceRelation, 0)
	for _, relation := range s.deps.Repository.Relations(scope, reqID) {
		if relation.Historical {
			continue
		}
		if query.DeliveryRound > 0 && relation.DeliveryRound != query.DeliveryRound {
			continue
		}
		if relation.EvidenceRef != "" {
			readable, err := s.deps.Artifacts.Readable(scope, relation.EvidenceRef)
			if err != nil {
				return nil, specconst.Wrap(err, specconst.DependencyDown)
			}
			if !readable {
				if !separable {
					return nil, specconst.New(specconst.Forbidden)
				}
				continue
			}
		}
		result = append(result, relation)
	}
	return result, nil
}

// project 按公开固定 Schema 生成证据与 ID 列表，不凭关系类型生成证据。
func project(relations []domain.TraceRelation) ([]any, []string, []string) {
	evidence := make([]any, 0)
	taskIDs := make([]string, 0)
	approvalIDs := make([]string, 0)
	for _, relation := range relations {
		if relation.Kind == domain.KindTask {
			taskIDs = append(taskIDs, relation.RelationRef)
		}
		if relation.Kind == domain.KindApproval {
			approvalIDs = append(approvalIDs, relation.RelationRef)
		}
		kind := domain.PublicKind(relation.Kind, relation.TestFact)
		if kind == "" || relation.EvidenceRef == "" {
			continue
		}
		evidence = append(evidence, map[string]any{"kind": kind, "ref": relation.RelationRef,
			"digest": relation.Digest, "binding_id": relation.BindingID,
			"delivery_round": nullableRound(relation.DeliveryRound),
			"attempt_id":     nullable(relation.AttemptID)})
		if len(evidence) >= contract.MaxLimit {
			break
		}
	}
	return evidence, sortStrings(taskIDs), sortStrings(approvalIDs)
}

// missingKinds 计算已确认缺项；权威不可用已在外层失败关闭。
func missingKinds(required []string, relations []domain.TraceRelation) []string {
	seen := make(map[string]bool, len(relations))
	for _, relation := range relations {
		seen[relation.Kind] = true
	}
	missing := make([]string, 0)
	for _, kind := range required {
		if !seen[kind] {
			missing = append(missing, kind)
		}
	}
	sort.Strings(missing)
	return missing
}

func sortStrings(values []string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	return result
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableRound(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

// EvidenceInput 是隔离工作区按需代码理解的必要引用，不保存源码或索引。
type EvidenceInput struct {
	SourceEventID string   `json:"source_event_id"`
	RequirementID string   `json:"requirement_id"`
	BindingID     string   `json:"binding_id"`
	TaskID        string   `json:"task_id,omitempty"`
	AttemptID     string   `json:"attempt_id,omitempty"`
	DesktopRound  string   `json:"desktop_round,omitempty"`
	RepositoryID  string   `json:"repository_id"`
	CommitSHA     string   `json:"commit_sha"`
	PathScope     []string `json:"path_scope"`
	ProfileRef    string   `json:"profile_ref"`
	SnapshotRef   string   `json:"worktree_snapshot_ref,omitempty"`
	ArtifactRef   string   `json:"artifact_ref"`
	Confirmed     bool     `json:"confirmed"`
}

// RegisterEvidence 只登记必要引用；权限不足、解析失败或影响未知标 UNCONFIRMED。
func (s *Service) RegisterEvidence(scope contract.Scope, input EvidenceInput, key string) (contract.Result, error) {
	if err := contract.ValidateID(input.SourceEventID); err != nil {
		return contract.Result{}, err
	}
	if err := contract.ValidateCommit(input.CommitSHA); err != nil {
		return contract.Result{}, err
	}
	paths := contract.NormalizePaths(input.PathScope)
	if len(paths) == 0 || input.ProfileRef == "" || input.ArtifactRef == "" {
		return contract.Result{}, specconst.New(specconst.Invalid)
	}
	if (input.DesktopRound == "") && (input.TaskID == "" || input.AttemptID == "") {
		return contract.Result{}, specconst.New(specconst.Missing)
	}
	impact := domain.ImpactUnconfirmed
	if input.Confirmed {
		impact = domain.ImpactModify
	}
	return s.execute(command(scope, KindEvidenceRef, key, input.SourceEventID, input.CommitSHA),
		func() (contract.Result, error) {
			if _, ok := s.deps.Repository.Binding(scope, input.RequirementID, input.BindingID); !ok {
				return contract.Result{}, specconst.New(specconst.NotFound)
			}
			id := contract.Digest(scope.Key(), input.SourceEventID)[7:23]
			ref := domain.AnalysisEvidenceRef{Scope: scope, ID: id,
				SourceEventID: input.SourceEventID, RequirementID: input.RequirementID,
				BindingID: input.BindingID, TaskID: input.TaskID, AttemptID: input.AttemptID,
				DesktopRound: input.DesktopRound, RepositoryID: input.RepositoryID,
				CommitSHA: input.CommitSHA, PathScope: paths, ProfileRef: input.ProfileRef,
				SnapshotRef: input.SnapshotRef, ArtifactRef: input.ArtifactRef,
				ImpactClass: impact, Digest: contract.Digest(input.CommitSHA, input.ProfileRef)}
			if err := s.deps.Repository.PutEvidenceRef(ref); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK, Data: map[string]any{"evidence_id": id,
				"impact_class": impact, "commit_sha": input.CommitSHA,
				"path_scope": paths, "profile_ref": input.ProfileRef}}, nil
		})
}
