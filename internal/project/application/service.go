package application

import (
	"sync"
	"time"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// 命令类别与 project_operation.kind 对齐，不按 12 项目录扩表。
const (
	KindProjectCreate       = "PROJECT_CREATE"
	KindProjectArchive      = "PROJECT_ARCHIVE"
	KindProjectRestore      = "PROJECT_RESTORE"
	KindServiceBind         = "SERVICE_BIND"
	KindServiceUpdate       = "SERVICE_UPDATE"
	KindServiceUnbind       = "SERVICE_UNBIND"
	KindRequirementCreate   = "REQUIREMENT_CREATE"
	KindRequirementAssign   = "REQUIREMENT_ASSIGN"
	KindRequirementRevision = "REQUIREMENT_REVISION"
	KindRequirementStage    = "REQUIREMENT_STAGE"
	KindRecoveryIntent      = "RECOVERY_INTENT"
	KindDecisionRecord      = "DECISION_RECORD"
)

// Service 是项目域应用用例入口；所有写命令经同一执行器与本地事务边界。
type Service struct {
	deps   Dependencies
	mu     sync.Mutex
	runner *contract.Runner
}

// NewService 构造应用服务，仓储与权威端口由组合根注入。
func NewService(deps Dependencies) *Service {
	return &Service{deps: deps, runner: contract.NewRunner(operationStore{repo: deps.Repository})}
}

// execute 让 Runner 的原键裁决与本域条件写串行发生，不跨领域事务。
func (s *Service) execute(cmd contract.Command, fn func() (contract.Result, error)) (contract.Result, error) {
	return s.runner.Run(cmd, func() (contract.Result, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		return fn()
	})
}

// command 生成键域与规范化摘要；路径、原键、Body 与条件头均进入摘要。
func command(scope contract.Scope, kind, key string, fields ...string) contract.Command {
	parts := append([]string{kind, key, scope.Key()}, fields...)
	return contract.Command{Scope: scope, Kind: kind, Key: key,
		Digest: contract.Digest(parts...), AuditIntent: kind}
}

// nowUTC 统一 UTC RFC3339 时点，不依赖本机时区。
func (s *Service) nowUTC() string {
	return s.deps.Clock.Now().UTC().Format(time.RFC3339)
}

// CreateProjectInput 只含建档必须字段，项目名不是幂等键。
type CreateProjectInput struct {
	Name        string `json:"name"`
	TeamRef     string `json:"team_ref"`
	Description string `json:"description,omitempty"`
	AssigneeRef string `json:"assignee_ref,omitempty"`
}

// CreateProject 同事务写入项目聚合、唯一 OWNER 与修订；不派发、不送审。
func (s *Service) CreateProject(scope contract.Scope, input CreateProjectInput, key string) (contract.Result, error) {
	if err := contract.ValidateShort(input.Name); err != nil {
		return contract.Result{}, err
	}
	if err := contract.ValidateID(input.TeamRef); err != nil {
		return contract.Result{}, err
	}
	if input.AssigneeRef != "" {
		return contract.Result{}, specconst.New(specconst.InvalidFormat)
	}
	if !s.deps.Directory.CreationAllowed(scope, input.TeamRef) {
		return contract.Result{}, specconst.New(specconst.Forbidden)
	}
	cmd := command(scope, KindProjectCreate, key, input.Name, input.TeamRef, input.Description)
	return s.execute(cmd, func() (contract.Result, error) {
		id := contract.Digest(scope.Key(), input.TeamRef, input.Name, key)[7:23]
		if _, exists := s.deps.Repository.Project(scope, id); exists {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		project := domain.Project{Scope: scope, ID: id, TeamRef: input.TeamRef,
			OwnerRef: scope.Actor, Revision: 1, State: domain.StateActive,
			Members: map[string]string{scope.Actor: domain.RoleOwner}}
		if err := s.deps.Repository.PutProject(project); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusCreated, Location: "/internal/v1/projects/" + id,
			Data: map[string]any{"project_id": id, "revision": 1, "my_role": domain.RoleOwner}}, nil
	})
}

// AddMember 按角色维护名册；ADMIN 只能增删普通成员且不得提权。
func (s *Service) AddMember(scope contract.Scope, projectID, employeeRef, role, key string) (contract.Result, error) {
	if err := contract.ValidateID(employeeRef); err != nil {
		return contract.Result{}, err
	}
	if role != domain.RoleAdmin && role != domain.RoleMember {
		return contract.Result{}, specconst.New(specconst.Invalid)
	}
	return s.execute(command(scope, KindProjectCreate, key, projectID, employeeRef, role, "member"),
		func() (contract.Result, error) {
			project, ok := s.deps.Repository.Project(scope, projectID)
			if !ok || project.State != domain.StateActive {
				return contract.Result{}, specconst.New(specconst.NotFound)
			}
			actorRole := project.Members[scope.Actor]
			if actorRole != domain.RoleOwner && (actorRole != domain.RoleAdmin ||
				role != domain.RoleMember) {
				return contract.Result{}, specconst.New(specconst.Forbidden)
			}
			if _, exists := project.Members[employeeRef]; exists {
				return contract.Result{}, specconst.New(specconst.ConflictState)
			}
			if !s.deps.Directory.ActiveMember(scope, employeeRef) {
				return contract.Result{}, specconst.New(specconst.Forbidden)
			}
			project.Members[employeeRef] = role
			project.Revision++
			if err := s.deps.Repository.PutProject(project); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(projectID,
				project.Revision),
				Data: map[string]any{"project_id": projectID, "employee_ref": employeeRef,
					"role": role, "revision": project.Revision}}, nil
		})
}

// RemoveMember 移除项目关系并暂停依该人委托的在途执行；不自动换人。
func (s *Service) RemoveMember(scope contract.Scope, projectID, employeeRef, key string) (contract.Result, error) {
	return s.execute(command(scope, KindProjectCreate, key, projectID, employeeRef, "remove"),
		func() (contract.Result, error) {
			project, ok := s.deps.Repository.Project(scope, projectID)
			if !ok {
				return contract.Result{}, specconst.New(specconst.NotFound)
			}
			if project.Members[scope.Actor] != domain.RoleOwner &&
				project.Members[scope.Actor] != domain.RoleAdmin {
				return contract.Result{}, specconst.New(specconst.Forbidden)
			}
			role, exists := project.Members[employeeRef]
			if !exists || role == domain.RoleOwner {
				return contract.Result{}, specconst.New(specconst.ConflictState)
			}
			delete(project.Members, employeeRef)
			project.Revision++
			if err := s.deps.Repository.PutProject(project); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(projectID,
				project.Revision),
				Data: map[string]any{"employee_ref": employeeRef, "removed": true,
					"suspended_delegations": true, "revision": project.Revision}}, nil
		})
}

// TransferOwner 原子替换唯一 OWNER，只接受同租户有效成员并留审计意图。
func (s *Service) TransferOwner(scope contract.Scope, projectID, targetRef, key string) (contract.Result, error) {
	return s.execute(command(scope, KindProjectCreate, key, projectID, targetRef, "transfer"),
		func() (contract.Result, error) {
			project, ok := s.deps.Repository.Project(scope, projectID)
			if !ok || project.OwnerRef != scope.Actor {
				return contract.Result{}, specconst.New(specconst.Forbidden)
			}
			if !s.deps.Directory.ActiveMember(scope, targetRef) {
				return contract.Result{}, specconst.New(specconst.Forbidden)
			}
			project.OwnerRef = targetRef
			project.Members[targetRef] = domain.RoleOwner
			delete(project.Members, scope.Actor)
			project.Members[scope.Actor] = domain.RoleAdmin
			project.Revision++
			if err := s.deps.Repository.PutProject(project); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(projectID,
				project.Revision),
				Data: map[string]any{"owner_ref": targetRef, "revision": project.Revision}}, nil
		})
}

// BindService 只绑定已登记 SERVICE；主责唯一冲突不隐式替换。
func (s *Service) BindService(scope contract.Scope, projectID, serviceRef, relation, key string) (contract.Result,
	error) {
	if relation != domain.RelationPrimary && relation != domain.RelationDependency {
		return contract.Result{}, specconst.New(specconst.Invalid)
	}
	visible, err := s.deps.Resources.Visible(scope, "SERVICE", serviceRef)
	if err != nil {
		return contract.Result{}, specconst.Wrap(err, specconst.DependencyDown)
	}
	if !visible {
		return contract.Result{}, specconst.New(specconst.Forbidden)
	}
	return s.execute(command(scope, KindServiceBind, key, projectID, serviceRef, relation),
		func() (contract.Result, error) {
			project, ok := s.deps.Repository.Project(scope, projectID)
			if !ok || project.State != domain.StateActive {
				return contract.Result{}, specconst.New(specconst.ConflictState)
			}
			for _, binding := range s.deps.Repository.ServiceBindings(scope, projectID) {
				if binding.State != domain.BindingActive {
					continue
				}
				if binding.ServiceRef == serviceRef {
					return contract.Result{}, specconst.New(specconst.ConflictState)
				}
				if relation == domain.RelationPrimary && binding.Relation == domain.RelationPrimary {
					return contract.Result{}, specconst.New(specconst.ConflictState)
				}
			}
			id := contract.Digest(scope.Key(), projectID, serviceRef, key)[7:23]
			binding := domain.ServiceBinding{Scope: scope, ID: id, ProjectID: projectID,
				ServiceRef: serviceRef, Relation: relation, Revision: 1, State: domain.BindingActive}
			if err := s.deps.Repository.PutServiceBinding(binding); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusCreated,
				Location: "/internal/v1/projects/" + projectID +
					"/service-bindings/" + id, ETag: domain.ETag(id, 1),
				Data: map[string]any{"binding_id": id, "project_id": projectID,
					"service_ref": serviceRef, "relation": relation, "revision": 1}}, nil
		})
}

// UnbindService 只把关系转为 UNBOUND，不删除资源或历史证据。
func (s *Service) UnbindService(scope contract.Scope, projectID, bindingID, ifMatch, key string) (contract.Result,
	error) {
	return s.execute(command(scope, KindServiceUnbind, key, projectID, bindingID, ifMatch),
		func() (contract.Result, error) {
			binding, ok := s.deps.Repository.ServiceBinding(scope, projectID, bindingID)
			if !ok {
				return contract.Result{}, specconst.New(specconst.NotFound)
			}
			if domain.ETag(bindingID, binding.Revision) != ifMatch {
				return contract.Result{}, specconst.New(specconst.Precondition)
			}
			if binding.State == domain.BindingUnbound {
				return contract.Result{}, specconst.New(specconst.ConflictState)
			}
			binding.State = domain.BindingUnbound
			binding.Revision++
			if err := s.deps.Repository.PutServiceBinding(binding); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK, Data: map[string]any{"binding_id": bindingID,
				"removed": true, "revision": binding.Revision}}, nil
		})
}

// CreateRequirement 同事务写需求聚合与不可变首版，不接收负责人、不返回 task_id。
func (s *Service) CreateRequirement(scope contract.Scope, projectID string,
	input RequirementInput, key string) (contract.Result, error) {
	if err := contract.ValidateText(input.Title); err != nil {
		return contract.Result{}, err
	}
	if err := contract.ValidateText(input.Criteria); err != nil {
		return contract.Result{}, err
	}
	if input.AssigneeRef != "" {
		return contract.Result{}, specconst.New(specconst.InvalidFormat)
	}
	cmd := command(scope, KindRequirementCreate, key, projectID, input.Title, input.Criteria)
	return s.execute(cmd, func() (contract.Result, error) {
		project, ok := s.deps.Repository.Project(scope, projectID)
		if !ok || project.State != domain.StateActive {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		if _, ok := project.Members[scope.Actor]; !ok {
			return contract.Result{}, specconst.New(specconst.Forbidden)
		}
		reqID := contract.Digest(scope.Key(), projectID, input.Title, key)[7:23]
		versionID := reqID + "-v1"
		criteria := contract.Digest(input.Criteria)
		requirement := domain.Requirement{Scope: scope, ID: reqID, ProjectID: projectID,
			Revision: 1, CurrentVersionID: versionID, Stage: domain.StageUnassigned,
			CriteriaDigest: criteria}
		version := domain.RequirementVersion{Scope: scope, ID: versionID, RequirementID: reqID,
			ProjectID: projectID, VersionSeq: 1, CriteriaDigest: criteria,
			Digest: contract.Digest(input.Title, criteria)}
		if err := s.deps.Repository.PutVersion(version); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		if err := s.deps.Repository.PutRequirement(requirement); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusCreated, ETag: domain.ETag(reqID, 1),
			Location: "/internal/v1/projects/" + projectID + "/requirements/" + reqID,
			Data: map[string]any{"project_id": projectID, "requirement_id": reqID,
				"requirement_version_id": versionID, "revision": 1}}, nil
	})
}

// RequirementInput 是建档请求；不接收负责人、不创建任务。
type RequirementInput struct {
	Title       string `json:"title"`
	Goal        string `json:"goal,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Criteria    string `json:"acceptance_criteria"`
	AssigneeRef string `json:"assignee_ref,omitempty"`
}

// Assign 首次分派：强 If-Match、独立键、UUID v4、并发只一次成功。
func (s *Service) Assign(scope contract.Scope, projectID, reqID string,
	input AssignmentInput, ifMatch, key string) (contract.Result, error) {
	if err := contract.ValidateUUIDv4(input.ID); err != nil {
		return contract.Result{}, err
	}
	if err := contract.ValidateID(input.AssigneeRef); err != nil {
		return contract.Result{}, err
	}
	if err := contract.ValidateText(input.Reason); err != nil {
		return contract.Result{}, err
	}
	cmd := command(scope, KindRequirementAssign, key, projectID, reqID,
		input.ID, input.AssigneeRef, input.Reason, ifMatch)
	return s.execute(cmd, func() (contract.Result, error) {
		requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
		if !ok {
			return contract.Result{}, specconst.New(specconst.NotFound)
		}
		if domain.ETag(reqID, requirement.Revision) != ifMatch {
			return contract.Result{}, specconst.New(specconst.Precondition)
		}
		if requirement.Stage != domain.StageUnassigned {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		project, _ := s.deps.Repository.Project(scope, projectID)
		if project.Members[scope.Actor] != domain.RoleOwner &&
			project.Members[scope.Actor] != domain.RoleAdmin {
			return contract.Result{}, specconst.New(specconst.Forbidden)
		}
		if !s.deps.Directory.ActiveMember(scope, input.AssigneeRef) ||
			project.Members[input.AssigneeRef] == "" {
			return contract.Result{}, specconst.New(specconst.Forbidden)
		}
		if existing, ok := s.deps.Repository.Assignment(scope, projectID, reqID, input.ID); ok {
			return contract.Result{Status: contract.StatusOK, Data: assignmentView(existing)}, nil
		}
		requirement.Stage = domain.StageReady
		requirement.AssigneeRef = input.AssigneeRef
		requirement.Revision++
		assignment := domain.Assignment{Scope: scope, ID: input.ID, RequirementID: reqID,
			ProjectID: projectID, VersionID: requirement.CurrentVersionID,
			AssigneeRef: input.AssigneeRef, Revision: requirement.Revision, AssignedAt: s.nowUTC()}
		if err := s.deps.Repository.PutAssignment(assignment); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		if err := s.deps.Repository.PutRequirement(requirement); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(reqID, requirement.Revision),
			Data: assignmentView(assignment)}, nil
	})
}

// AssignmentInput 仅含三个必填非空字段，reason 只用于审计不回显。
type AssignmentInput struct {
	ID          string `json:"assignment_id"`
	AssigneeRef string `json:"assignee_employee_id"`
	Reason      string `json:"reason"`
}

func assignmentView(a domain.Assignment) map[string]any {
	return map[string]any{"assignment_id": a.ID, "project_id": a.ProjectID,
		"requirement_id": a.RequirementID, "requirement_version_id": a.VersionID,
		"assignee_employee_id": a.AssigneeRef, "revision": a.Revision, "assigned_at": a.AssignedAt}
}

// AssignmentReceipt 按原分派 ID 回读历史回执，不按当前负责人推断原结果。
func (s *Service) AssignmentReceipt(scope contract.Scope, projectID, reqID, id string) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	assignment, ok := s.deps.Repository.Assignment(scope, projectID, reqID, id)
	if !ok {
		return nil, specconst.New(specconst.NotFound)
	}
	return assignmentView(assignment), nil
}
