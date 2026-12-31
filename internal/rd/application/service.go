package application

import (
	"strings"
	"sync"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

// 命令类别与 rd_operation.kind 对齐，不按目录或线规扩表。
const (
	KindSpecBindingCreate = "SPEC_BINDING_CREATE"
	KindTraceRelation     = "TRACE_RELATION_RECORD"
	KindProjectCodeRef    = "PROJECT_CODE_REF"
	KindEvidenceRef       = "EVIDENCE_REF_RECORD"
	KindRecovery          = "RECOVERY_INTENT"
)

// Service 是研发域应用用例入口，命令与条件写在同一本域事务边界。
type Service struct {
	deps   Dependencies
	mu     sync.Mutex
	runner *contract.Runner
}

// NewService 构造应用服务，端口由组合根注入。
func NewService(deps Dependencies) *Service {
	return &Service{deps: deps, runner: contract.NewRunner(operationStore{repo: deps.Repository})}
}

func (s *Service) execute(cmd contract.Command, fn func() (contract.Result, error)) (contract.Result, error) {
	return s.runner.Run(cmd, func() (contract.Result, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		return fn()
	})
}

func command(scope contract.Scope, kind, key string, fields ...string) contract.Command {
	parts := append([]string{kind, key, scope.Key()}, fields...)
	return contract.Command{Scope: scope, Kind: kind, Key: key,
		Digest: contract.Digest(parts...), AuditIntent: kind}
}

// SpecBindingInput 是创建规格绑定的完整锁定字段，tasks 不是执行子任务。
type SpecBindingInput struct {
	VersionID           string   `json:"requirement_version_id"`
	RequirementRevision int64    `json:"requirement_revision"`
	TaskID              string   `json:"task_id"`
	Spec                Ref      `json:"spec"`
	Design              Ref      `json:"design"`
	Tasks               Ref      `json:"tasks"`
	Evidence            []Ref    `json:"evidence"`
	PrimaryServiceRef   string   `json:"primary_service_ref"`
	RepositoryID        string   `json:"repository_id"`
	BaselineCommit      string   `json:"baseline_commit"`
	Paths               []string `json:"paths"`
	ReviewScopeRef      Ref      `json:"review_scope_ref"`
}

// Ref 是不可变成果引用三元组，正文归成果权威。
type Ref struct {
	ID        string `json:"id"`
	VersionID string `json:"version_id"`
	Digest    string `json:"digest"`
}

// Text 返回 Ref 的规范化稳定引用，供摘要与回读使用。
func (r Ref) Text() string { return r.ID + "/" + r.VersionID + "/" + r.Digest }

// CreateSpecBinding 核验当前项目事实与每个 Ref 后创建绑定；不批准、不派发。
func (s *Service) CreateSpecBinding(scope contract.Scope, projectID, reqID string,
	input SpecBindingInput, key string) (contract.Result, error) {
	if err := s.validateBindingInput(scope, projectID, reqID, input); err != nil {
		return contract.Result{}, err
	}
	paths := contract.NormalizePaths(input.Paths)
	digest := bindingDigest(input, paths)
	cmd := command(scope, KindSpecBindingCreate, key, reqID, digest)
	return s.execute(cmd, func() (contract.Result, error) {
		fact, err := s.deps.Project.CurrentFact(scope, projectID, reqID)
		if err != nil {
			return contract.Result{}, err
		}
		if fact.VersionID != input.VersionID || fact.Revision != input.RequirementRevision ||
			(fact.MainTaskID != "" && fact.MainTaskID != input.TaskID) {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		if fact.PrimaryServiceRef != input.PrimaryServiceRef {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		id := contract.Digest(scope.Key(), reqID, digest)[7:23]
		for _, existing := range s.deps.Repository.Bindings(scope, reqID) {
			if existing.Digest == digest && existing.State == domain.BindingActive {
				return contract.Result{Status: contract.StatusCreated, Data: bindingView(existing)}, nil
			}
			if existing.State == domain.BindingActive && existing.VersionID == input.VersionID &&
				existing.TaskID == input.TaskID {
				existing.State = domain.BindingSuperseded
				if err := s.deps.Repository.PutBinding(existing); err != nil {
					return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
				}
			}
		}
		binding := domain.SpecBinding{Scope: scope, ID: id, RequirementID: reqID,
			VersionID: input.VersionID, RequirementRevision: input.RequirementRevision,
			TaskID: input.TaskID, SpecRef: input.Spec.Text(), DesignRef: input.Design.Text(),
			TasksRef: input.Tasks.Text(), PrimaryServiceRef: input.PrimaryServiceRef,
			RepositoryID: input.RepositoryID, BaselineCommit: input.BaselineCommit,
			Paths: paths, ReviewScopeRef: input.ReviewScopeRef.Text(), Digest: digest,
			State: domain.BindingActive}
		for _, ref := range input.Evidence {
			binding.EvidenceRefs = append(binding.EvidenceRefs, ref.Text())
		}
		if err := s.deps.Repository.PutBinding(binding); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusCreated, Location: "/internal/v1/requirements/" + reqID +
			"/spec-bindings/" + id, Data: bindingView(binding)}, nil
	})
}

// validateBindingInput 逐项校验字段与在线读回成果 Ref、CODE 映射和基准提交。
func (s *Service) validateBindingInput(scope contract.Scope, projectID, reqID string,
	input SpecBindingInput) error {
	if err := contract.ValidateID(input.VersionID); err != nil {
		return err
	}
	if err := contract.ValidateID(input.TaskID); err != nil {
		return err
	}
	if input.RequirementRevision < 1 || len(input.Paths) == 0 {
		return specconst.New(specconst.Invalid)
	}
	if err := contract.ValidateID(input.PrimaryServiceRef); err != nil {
		return err
	}
	if err := contract.ValidateID(input.RepositoryID); err != nil {
		return err
	}
	if err := contract.ValidateCommit(input.BaselineCommit); err != nil {
		return err
	}
	for _, ref := range []Ref{input.Spec, input.Design, input.Tasks, input.ReviewScopeRef} {
		if err := s.checkRef(scope, ref); err != nil {
			return err
		}
	}
	for _, ref := range input.Evidence {
		if err := s.checkRef(scope, ref); err != nil {
			return err
		}
	}
	_, _, ok := s.deps.Project.CodeRelation(scope, projectID, input.RepositoryID)
	if !ok {
		return specconst.New(specconst.Forbidden)
	}
	return nil
}

// checkRef 以可信来源读回 Ref，不以摘要或自报字段代替在线读回。
func (s *Service) checkRef(scope contract.Scope, ref Ref) error {
	if err := contract.ValidateID(ref.ID); err != nil {
		return err
	}
	if err := contract.ValidateID(ref.VersionID); err != nil {
		return err
	}
	if err := contract.ValidateDigest(ref.Digest); err != nil {
		return err
	}
	readable, err := s.deps.Artifacts.Readable(scope, ref.Text())
	if err != nil {
		return specconst.Wrap(err, specconst.DependencyDown)
	}
	if !readable {
		return specconst.New(specconst.NotFound)
	}
	return nil
}

// bindingDigest 对规范化字段、排序去重路径与 Ref 计算完整绑定摘要。
func bindingDigest(input SpecBindingInput, paths []string) string {
	fields := []string{input.VersionID, itoa(input.RequirementRevision), input.TaskID,
		input.Spec.Text(), input.Design.Text(), input.Tasks.Text(), input.PrimaryServiceRef,
		input.RepositoryID, input.BaselineCommit, strings.Join(paths, "|"), input.ReviewScopeRef.Text()}
	for _, ref := range input.Evidence {
		fields = append(fields, ref.Text())
	}
	return contract.Digest(fields...)
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	buf := make([]byte, 0, 20)
	for value > 0 {
		buf = append(buf, byte('0'+value%10))
		value /= 10
	}
	for left, right := 0, len(buf)-1; left < right; left, right = left+1, right-1 {
		buf[left], buf[right] = buf[right], buf[left]
	}
	return string(buf)
}

func bindingView(b domain.SpecBinding) map[string]any {
	return map[string]any{"binding_id": b.ID, "requirement_id": b.RequirementID,
		"requirement_version_id": b.VersionID, "task_id": b.TaskID,
		"spec_ref": b.SpecRef, "design_ref": b.DesignRef, "tasks_ref": b.TasksRef,
		"primary_service_ref": b.PrimaryServiceRef, "repository_id": b.RepositoryID,
		"baseline_commit": b.BaselineCommit, "paths": b.Paths,
		"binding_digest": b.Digest, "state": b.State}
}

// GetSpecBinding 按 requirement_id＋binding_id 精确读取，每次重新验权。
func (s *Service) GetSpecBinding(scope contract.Scope, projectID, reqID, bindingID string) (any, error) {
	if err := contract.ValidateID(bindingID); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.deps.Project.CurrentFact(scope, projectID, reqID); err != nil {
		return nil, err
	}
	binding, ok := s.deps.Repository.Binding(scope, reqID, bindingID)
	if !ok {
		return nil, specconst.New(specconst.NotFound)
	}
	view := bindingView(binding)
	if binding.State == domain.BindingSuperseded {
		view["usable_for_current_action"] = false
	}
	return view, nil
}

// RegisterCodeRef 只保存项目域权威关系的稳定引用与允许范围。
func (s *Service) RegisterCodeRef(scope contract.Scope, projectID, codeRef string,
	paths []string, key string) (contract.Result, error) {
	if err := contract.ValidateID(codeRef); err != nil {
		return contract.Result{}, err
	}
	normalized := contract.NormalizePaths(paths)
	if len(normalized) == 0 {
		return contract.Result{}, specconst.New(specconst.Invalid)
	}
	relationRef, revision, ok := s.deps.Project.CodeRelation(scope, projectID, codeRef)
	if !ok {
		return contract.Result{}, specconst.New(specconst.Forbidden)
	}
	return s.execute(command(scope, KindProjectCodeRef, key, projectID, codeRef, relationRef, itoa(revision)),
		func() (contract.Result, error) {
			ref := domain.ProjectCodeRef{Scope: scope, ProjectID: projectID,
				CodeResourceRef: codeRef, RelationRef: relationRef, RelationRevision: revision,
				AllowedPaths: normalized, Digest: contract.Digest(relationRef, itoa(revision),
					strings.Join(normalized, "|")), State: domain.RefActive}
			if err := s.deps.Repository.PutCodeRef(ref); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK,
				Data: map[string]any{"relation_ref": relationRef,
					"relation_revision": revision, "state": domain.RefActive}}, nil
		})
}

// VerifyCodeRef 逐仓逐证据验权；解绑或修订变化后旧引用不得沿用。
func (s *Service) VerifyCodeRef(scope contract.Scope, projectID, codeRef, relationRef string,
	revision int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.deps.Repository.CodeRef(scope, projectID, codeRef)
	if !ok || stored.State == domain.RefUnbound {
		return specconst.New(specconst.Forbidden)
	}
	current, currentRevision, ok := s.deps.Project.CodeRelation(scope, projectID, codeRef)
	if !ok || current != relationRef || currentRevision != revision ||
		stored.RelationRevision != currentRevision {
		return specconst.New(specconst.Forbidden)
	}
	return nil
}
