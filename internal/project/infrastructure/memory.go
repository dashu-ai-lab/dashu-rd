// Package infrastructure 提供项目管理域独立库的仓储适配。
// 内存实现只用于隔离测试与开发线证据；生产装配由组合根注入真实库角色。
package infrastructure

import (
	"sync"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// Store 是 project_management 单库端口的内存适配，所有键都带可信作用域。
type Store struct {
	mu          sync.RWMutex
	projects    map[string]domain.Project
	services    map[string]domain.ServiceBinding
	codes       map[string]domain.CodeBinding
	reqs        map[string]domain.Requirement
	versions    map[string]domain.RequirementVersion
	assignments map[string]domain.Assignment
	submissions map[string]domain.AcceptanceSubmission
	decisions   map[string]domain.Decision
	operations  map[string]contract.OperationRecord
}

// NewStore 构造隔离仓储；不与研发协作域共享连接、事务或写角色。
func NewStore() *Store {
	return &Store{
		projects: make(map[string]domain.Project), services: make(map[string]domain.ServiceBinding),
		codes: make(map[string]domain.CodeBinding), reqs: make(map[string]domain.Requirement),
		versions:    make(map[string]domain.RequirementVersion),
		assignments: make(map[string]domain.Assignment),
		submissions: make(map[string]domain.AcceptanceSubmission),
		decisions:   make(map[string]domain.Decision),
		operations:  make(map[string]contract.OperationRecord),
	}
}

func key(scope contract.Scope, parts ...string) string {
	result := scope.Environment + "/" + scope.Tenant
	for _, part := range parts {
		result += "/" + part
	}
	return result
}

func cloneProject(project domain.Project) domain.Project {
	members := make(map[string]string, len(project.Members))
	for ref, role := range project.Members {
		members[ref] = role
	}
	project.Members = members
	return project
}

// Project 按作用域读取项目；返回副本避免并发写名册产生竞态。
func (s *Store) Project(scope contract.Scope, id string) (domain.Project, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	project, ok := s.projects[key(scope, "project", id)]
	return cloneProject(project), ok
}

// Projects 列出同一作用域下全部项目，供应用层按当前授权过滤。
func (s *Store) Projects(scope contract.Scope) []domain.Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.Project, 0)
	for stored, project := range s.projects {
		if len(stored) >= len(key(scope)) && stored[:len(key(scope))] == key(scope) {
			result = append(result, cloneProject(project))
		}
	}
	return result
}

// PutProject 写入同一条件写事务内的项目聚合。
func (s *Store) PutProject(project domain.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projects[key(project.Scope, "project", project.ID)] = cloneProject(project)
	return nil
}

// ServiceBinding 读取项目与 SERVICE 关系。
func (s *Store) ServiceBinding(scope contract.Scope, projectID, id string) (domain.ServiceBinding, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	binding, ok := s.services[key(scope, "service", projectID, id)]
	return binding, ok
}

// ServiceBindings 列出同一项目下的服务关系，供主责唯一与列表投影判定。
func (s *Store) ServiceBindings(scope contract.Scope, projectID string) []domain.ServiceBinding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefix := key(scope, "service", projectID)
	result := make([]domain.ServiceBinding, 0)
	for stored, binding := range s.services {
		if len(stored) >= len(prefix) && stored[:len(prefix)] == prefix {
			result = append(result, binding)
		}
	}
	return result
}

// PutServiceBinding 写入服务关系及修订。
func (s *Store) PutServiceBinding(binding domain.ServiceBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.services[key(binding.Scope, "service", binding.ProjectID, binding.ID)] = binding
	return nil
}

// CodeBinding 读取项目与 CODE 关系；不授予源 ACL。
func (s *Store) CodeBinding(scope contract.Scope, projectID, id string) (domain.CodeBinding, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	binding, ok := s.codes[key(scope, "code", projectID, id)]
	return binding, ok
}

// PutCodeBinding 写入 CODE 关系及修订。
func (s *Store) PutCodeBinding(binding domain.CodeBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[key(binding.Scope, "code", binding.ProjectID, binding.ID)] = binding
	return nil
}

// Requirement 读取需求聚合。
func (s *Store) Requirement(scope contract.Scope, projectID, id string) (domain.Requirement, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	req, ok := s.reqs[key(scope, "requirement", projectID, id)]
	return req, ok
}

// Requirements 列出同一项目下的需求。
func (s *Store) Requirements(scope contract.Scope, projectID string) []domain.Requirement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefix := key(scope, "requirement", projectID)
	result := make([]domain.Requirement, 0)
	for stored, req := range s.reqs {
		if len(stored) >= len(prefix) && stored[:len(prefix)] == prefix {
			result = append(result, req)
		}
	}
	return result
}

// PutRequirement 按当前修订条件写需求聚合。
func (s *Store) PutRequirement(req domain.Requirement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs[key(req.Scope, "requirement", req.ProjectID, req.ID)] = req
	return nil
}

// Version 读取不可变需求版本。
func (s *Store) Version(scope contract.Scope, projectID, reqID, id string) (domain.RequirementVersion, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	version, ok := s.versions[key(scope, "version", projectID, reqID, id)]
	return version, ok
}

// PutVersion 追加不可变版本，历史版本不覆盖。
func (s *Store) PutVersion(version domain.RequirementVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored := key(version.Scope, "version", version.ProjectID, version.RequirementID, version.ID)
	if _, exists := s.versions[stored]; exists {
		return contract.ErrImmutableVersion
	}
	s.versions[stored] = version
	return nil
}

// Assignment 按原分派 ID 读取回执。
func (s *Store) Assignment(scope contract.Scope, projectID, reqID, id string) (domain.Assignment, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.assignments[key(scope, "assignment", projectID, reqID, id)]
	return a, ok
}

// PutAssignment 写入首次分派回执。
func (s *Store) PutAssignment(a domain.Assignment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.assignments[key(a.Scope, "assignment", a.ProjectID, a.RequirementID, a.ID)] = a
	return nil
}

// Submission 读取验收提交意图。
func (s *Store) Submission(scope contract.Scope, projectID, reqID, id string) (domain.AcceptanceSubmission, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.submissions[key(scope, "submission", projectID, reqID, id)]
	return sub, ok
}

// PutSubmission 写入验收提交意图与审批引用。
func (s *Store) PutSubmission(sub domain.AcceptanceSubmission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.submissions[key(sub.Scope, "submission", sub.ProjectID, sub.RequirementID, sub.ID)] = sub
	return nil
}

// Decision 读取项目范围具名决议。
func (s *Store) Decision(scope contract.Scope, projectID, id string) (domain.Decision, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	decision, ok := s.decisions[key(scope, "decision", projectID, id)]
	return decision, ok
}

// PutDecision 写入具名决议。
func (s *Store) PutDecision(decision domain.Decision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decisions[key(decision.Scope, "decision", decision.ProjectID, decision.ID)] = decision
	return nil
}

// LookupOperation 按完整键域读取持久命令回执。
func (s *Store) LookupOperation(domainKey string) (contract.OperationRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, ok := s.operations[domainKey]
	return record, ok
}

// PutOperation 原子登记命令状态、摘要、回执与最小审计意图。
func (s *Store) PutOperation(record contract.OperationRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.operations[record.Key] = record
	return nil
}
