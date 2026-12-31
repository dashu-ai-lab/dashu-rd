// Package infrastructure 提供研发协作域独立库 rd_collaboration 的仓储适配。
// 只有稳定引用与必要证据引用，不建集中索引、工作区临时索引或跨域镜像。
package infrastructure

import (
	"sync"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

// Store 是 rd_collaboration 单库端口的内存适配，与项目库无共享写角色。
type Store struct {
	mu         sync.RWMutex
	bindings   map[string]domain.SpecBinding
	relations  map[string]domain.TraceRelation
	codeRefs   map[string]domain.ProjectCodeRef
	evidence   map[string]domain.AnalysisEvidenceRef
	operations map[string]contract.OperationRecord
}

// NewStore 构造隔离仓储；作用域与键域独立，不与项目域共用事务。
func NewStore() *Store {
	return &Store{
		bindings:   make(map[string]domain.SpecBinding),
		relations:  make(map[string]domain.TraceRelation),
		codeRefs:   make(map[string]domain.ProjectCodeRef),
		evidence:   make(map[string]domain.AnalysisEvidenceRef),
		operations: make(map[string]contract.OperationRecord),
	}
}

func key(scope contract.Scope, parts ...string) string {
	result := scope.Environment + "/" + scope.Tenant
	for _, part := range parts {
		result += "/" + part
	}
	return result
}

func prefix(scope contract.Scope, parts ...string) string { return key(scope, parts...) }

// Binding 按确切需求与绑定 ID 读取，不按名称或最新时间猜测。
func (s *Store) Binding(scope contract.Scope, reqID, id string) (domain.SpecBinding, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	binding, ok := s.bindings[key(scope, "binding", reqID, id)]
	return binding, ok
}

// Bindings 列出同一需求下的绑定历史，供唯一 ACTIVE 与 SUPERSEDED 判定。
func (s *Store) Bindings(scope contract.Scope, reqID string) []domain.SpecBinding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := prefix(scope, "binding", reqID)
	result := make([]domain.SpecBinding, 0)
	for stored, binding := range s.bindings {
		if len(stored) >= len(p) && stored[:len(p)] == p {
			result = append(result, binding)
		}
	}
	return result
}

// PutBinding 写入不可变绑定或同事务内的 SUPERSEDED 状态迁移。
func (s *Store) PutBinding(binding domain.SpecBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bindings[key(binding.Scope, "binding", binding.RequirementID, binding.ID)] = binding
	return nil
}

// Relation 按可信源事件标识读取去重坐标。
func (s *Store) Relation(scope contract.Scope, eventID string) (domain.TraceRelation, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	relation, ok := s.relations[key(scope, "relation", eventID)]
	return relation, ok
}

// Relations 列出同一需求下的追溯关系。
func (s *Store) Relations(scope contract.Scope, reqID string) []domain.TraceRelation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.TraceRelation, 0)
	for eventID, relation := range s.relations {
		if relation.RequirementID == reqID && len(eventID) >= len(key(scope)) &&
			eventID[:len(key(scope))] == key(scope) {
			result = append(result, relation)
		}
	}
	return result
}

// PutRelation 写入源事件去重后的追溯关系引用。
func (s *Store) PutRelation(relation domain.TraceRelation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relations[key(relation.Scope, "relation", relation.SourceEventID)] = relation
	return nil
}

// CodeRef 读取获准 CODE 关系引用态，不是项目域权威关系。
func (s *Store) CodeRef(scope contract.Scope, projectID, codeRef string) (domain.ProjectCodeRef, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ref, ok := s.codeRefs[key(scope, "code", projectID, codeRef)]
	return ref, ok
}

// PutCodeRef 写入关系引用与允许范围。
func (s *Store) PutCodeRef(ref domain.ProjectCodeRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codeRefs[key(ref.Scope, "code", ref.ProjectID, ref.CodeResourceRef)] = ref
	return nil
}

// EvidenceRef 读取按需代码理解证据引用。
func (s *Store) EvidenceRef(scope contract.Scope, id string) (domain.AnalysisEvidenceRef, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ref, ok := s.evidence[key(scope, "evidence", id)]
	return ref, ok
}

// PutEvidenceRef 写入证据引用；源码与索引一律不落库。
func (s *Store) PutEvidenceRef(ref domain.AnalysisEvidenceRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evidence[key(ref.Scope, "evidence", ref.ID)] = ref
	return nil
}

// LookupOperation 按完整键域读取本域持久命令回执。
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
