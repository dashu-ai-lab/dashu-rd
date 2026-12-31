package application

import (
	"sort"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// ContentScope 按当前项目范围、评审分派与内容权威交集过滤敏感内容。
type ContentScope struct {
	EmployeeRef      string
	ExternalReviewer bool
	RequirementID    string
	VersionID        string
}

// ListProjects 按当前授权返回可见项目；真实空结果与失败关闭分开。
func (s *Service) ListProjects(scope contract.Scope, limit int) (any, error) {
	resolved, err := contract.ValidateLimit(limit)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]map[string]any, 0, resolved)
	for _, project := range s.visibleProjects(scope) {
		items = append(items, map[string]any{"id": project.ID, "allowed_actions": []string{"read"}})
	}
	sort.Slice(items, func(i, j int) bool { return items[i]["id"].(string) < items[j]["id"].(string) })
	if len(items) > resolved {
		items = items[:resolved]
	}
	return map[string]any{"items": items, "next_cursor": nil}, nil
}

// visibleProjects 只列当前主体是有效成员的项目，不泄露无权对象数量。
func (s *Service) visibleProjects(scope contract.Scope) []domain.Project {
	projects := s.deps.Repository.Projects(scope)
	result := make([]domain.Project, 0, len(projects))
	for _, project := range projects {
		if project.State == domain.StateActive && project.Members[scope.Actor] != "" {
			result = append(result, project)
		}
	}
	return result
}

// GetProject 返回项目元数据；未授权或权威不可用失败关闭。
func (s *Service) GetProject(scope contract.Scope, projectID string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.deps.Repository.Project(scope, projectID)
	if !ok {
		return nil, specconst.New(specconst.NotFound)
	}
	if project.Members[scope.Actor] == "" {
		return nil, specconst.New(specconst.Forbidden)
	}
	if err := s.requireAuthority(scope); err != nil {
		return nil, err
	}
	return map[string]any{"id": project.ID, "name": project.TeamRef,
		"description": "项目元数据", "allowed_actions": []string{"read"}}, nil
}

// ListProjectServices 只返回当前有权且资源中心可见的关系引用。
func (s *Service) ListProjectServices(scope contract.Scope, projectID string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.deps.Repository.Project(scope, projectID)
	if !ok || project.Members[scope.Actor] == "" {
		return nil, specconst.New(specconst.NotFound)
	}
	items := make([]map[string]any, 0)
	for _, binding := range s.deps.Repository.ServiceBindings(scope, projectID) {
		if binding.State != domain.BindingActive {
			continue
		}
		visible, err := s.deps.Resources.Visible(scope, "SERVICE", binding.ServiceRef)
		if err != nil {
			return nil, specconst.Wrap(err, specconst.DependencyDown)
		}
		if visible {
			items = append(items, map[string]any{"id": binding.ServiceRef, "name": binding.ServiceRef,
				"description": "已登记服务", "allowed_actions": []string{"read"}})
		}
	}
	return map[string]any{"items": items, "next_cursor": nil}, nil
}

// GetServiceBinding 按绑定 ID 精确读取，并回读当前资源权限。
func (s *Service) GetServiceBinding(scope contract.Scope, projectID, bindingID string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.deps.Repository.Project(scope, projectID)
	if !ok || project.Members[scope.Actor] == "" {
		return nil, specconst.New(specconst.NotFound)
	}
	binding, ok := s.deps.Repository.ServiceBinding(scope, projectID, bindingID)
	if !ok {
		return nil, specconst.New(specconst.NotFound)
	}
	visible, err := s.deps.Resources.Visible(scope, "SERVICE", binding.ServiceRef)
	if err != nil {
		return nil, specconst.Wrap(err, specconst.DependencyDown)
	}
	if !visible {
		return nil, specconst.New(specconst.Forbidden)
	}
	return map[string]any{"binding_id": binding.ID, "project_id": projectID,
		"service_ref": binding.ServiceRef, "relation": binding.Relation,
		"revision": binding.Revision}, nil
}

// GetRequirement 返回当前修订、负责人与强标签，不复制任务或审批终态。
func (s *Service) GetRequirement(scope contract.Scope, projectID, reqID string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
	if !ok {
		return nil, specconst.New(specconst.NotFound)
	}
	if err := s.checkContent(scope, projectID, ContentScope{EmployeeRef: scope.Actor,
		RequirementID: reqID, VersionID: requirement.CurrentVersionID}); err != nil {
		return nil, err
	}
	return map[string]any{"project_id": projectID, "requirement_id": reqID,
		"requirement_version_id": requirement.CurrentVersionID, "revision": requirement.Revision,
		"assignee_employee_id": nullable(requirement.AssigneeRef), "stage": requirement.Stage,
		"etag": domain.ETag(reqID, requirement.Revision)}, nil
}

// GetDecision 读取具名决议；无权时隐藏而非返回空摘要。
func (s *Service) GetDecision(scope contract.Scope, projectID, decisionID string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.deps.Repository.Project(scope, projectID)
	if !ok || project.Members[scope.Actor] == "" {
		return nil, specconst.New(specconst.NotFound)
	}
	decision, ok := s.deps.Repository.Decision(scope, projectID, decisionID)
	if !ok {
		return nil, specconst.New(specconst.NotFound)
	}
	return map[string]any{"id": decision.ID, "project_id": projectID,
		"evidence_ref": decision.EvidenceRef, "summary": decision.Summary}, nil
}

// FilterContent 按内容权威交集过滤详情、搜索、摘要、通知、导出与模型上下文。
// 无法可靠分割时整段拒绝，未知权限失败关闭，不泄露无权项数量或异常原因。
func (s *Service) FilterContent(scope contract.Scope, projectID string,
	view ContentScope, segments []string, separable bool) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkContent(scope, projectID, view); err != nil {
		return nil, err
	}
	if !separable {
		return nil, specconst.New(specconst.Forbidden)
	}
	if err := s.requireAuthority(scope); err != nil {
		return nil, err
	}
	return segments, nil
}

// checkContent 判定项目成员或受派外部评审人的当前分派有效版本。
func (s *Service) checkContent(scope contract.Scope, projectID string, view ContentScope) error {
	project, ok := s.deps.Repository.Project(scope, projectID)
	if !ok {
		return specconst.New(specconst.NotFound)
	}
	if project.Members[view.EmployeeRef] != "" {
		return nil
	}
	if !view.ExternalReviewer {
		return specconst.New(specconst.NotFound)
	}
	requirement, ok := s.deps.Repository.Requirement(scope, projectID, view.RequirementID)
	if !ok || view.VersionID != requirement.CurrentVersionID || requirement.AssigneeRef == "" {
		return specconst.New(specconst.NotFound)
	}
	return nil
}

// requireAuthority 只用于表达权威可用性；真实权威由注入端口在线判定。
func (s *Service) requireAuthority(scope contract.Scope) error {
	if scope.Tenant == "" || scope.Environment == "" {
		return specconst.New(specconst.PolicyDown)
	}
	return nil
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}
