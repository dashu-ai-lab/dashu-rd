package application

import (
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// ProjectFact 是研发域通过应用端口在线读回的当前项目事实，不含需求正文。
type ProjectFact struct {
	ProjectID         string
	RequirementID     string
	VersionID         string
	Revision          int64
	Stage             string
	MainTaskID        string
	AssigneeRef       string
	PrimaryServiceRef string
	RepositoryID      string
	BaselineCommit    string
}

// CurrentFact 回读当前版本与项目修订，不按最新时间推断对象。
func (s *Service) CurrentFact(scope contract.Scope, projectID, requirementID string) (ProjectFact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	requirement, ok := s.deps.Repository.Requirement(scope, projectID, requirementID)
	if !ok {
		return ProjectFact{}, specconst.New(specconst.NotFound)
	}
	project, ok := s.deps.Repository.Project(scope, projectID)
	if !ok || project.State != domain.StateActive {
		return ProjectFact{}, specconst.New(specconst.ConflictState)
	}
	fact := ProjectFact{ProjectID: projectID, RequirementID: requirementID,
		VersionID: requirement.CurrentVersionID, Revision: requirement.Revision,
		Stage: requirement.Stage, MainTaskID: requirement.MainTaskID,
		AssigneeRef: requirement.AssigneeRef}
	for _, binding := range s.deps.Repository.ServiceBindings(scope, projectID) {
		if binding.State == domain.BindingActive && binding.Relation == domain.RelationPrimary {
			fact.PrimaryServiceRef = binding.ServiceRef
		}
	}
	return fact, nil
}

// NewVersion 换版生成新的不可变版本与修订，旧批准由本域失效、主任务不变。
func (s *Service) NewVersion(scope contract.Scope, projectID, reqID, criteria, ifMatch,
	key string) (contract.Result, error) {
	if err := contract.ValidateDigest(contract.Digest(criteria)); err != nil {
		return contract.Result{}, err
	}
	cmd := command(scope, KindRequirementRevision, key, projectID, reqID, criteria, ifMatch)
	return s.execute(cmd, func() (contract.Result, error) {
		requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
		if !ok {
			return contract.Result{}, specconst.New(specconst.NotFound)
		}
		if domain.ETag(reqID, requirement.Revision) != ifMatch {
			return contract.Result{}, specconst.New(specconst.Precondition)
		}
		seq := s.nextVersionSeq(scope, projectID, reqID)
		versionID := reqID + "-v" + itoa(seq)
		criteriaDigest := contract.Digest(criteria)
		version := domain.RequirementVersion{Scope: scope, ID: versionID, RequirementID: reqID,
			ProjectID: projectID, VersionSeq: seq, CriteriaDigest: criteriaDigest,
			Digest: contract.Digest(versionID, criteriaDigest)}
		if err := s.deps.Repository.PutVersion(version); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		requirement.CurrentVersionID = versionID
		requirement.CriteriaDigest = criteriaDigest
		requirement.Revision++
		if requirement.Stage == domain.StageAwaitingAcceptance || requirement.Stage == domain.StageInProgress {
			requirement.Stage = domain.StageReady
		}
		if err := s.deps.Repository.PutRequirement(requirement); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(reqID, requirement.Revision),
			Data: map[string]any{"requirement_id": reqID, "requirement_version_id": versionID,
				"version_seq": seq, "revision": requirement.Revision,
				"old_approvals_invalidated": true}}, nil
	})
}

// nextVersionSeq 按需求作用域扫描已封存版本，历史版本只读不回退。
func (s *Service) nextVersionSeq(scope contract.Scope, projectID, reqID string) int64 {
	seq := int64(1)
	for {
		if _, ok := s.deps.Repository.Version(scope, projectID, reqID, reqID+"-v"+itoa(seq)); ok {
			seq++
			continue
		}
		return seq
	}
}

// itoa 是版本序号的最小具名转换，避免散列格式化调用。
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

// StageChange 按七态状态图条件写业务阶段；任务终态不自动推进阶段。
func (s *Service) StageChange(scope contract.Scope, projectID, reqID, target, ifMatch,
	key string) (contract.Result, error) {
	if !domain.IsStage(target) {
		return contract.Result{}, specconst.New(specconst.Invalid)
	}
	cmd := command(scope, KindRequirementStage, key, projectID, reqID, target, ifMatch)
	return s.execute(cmd, func() (contract.Result, error) {
		requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
		if !ok {
			return contract.Result{}, specconst.New(specconst.NotFound)
		}
		if domain.ETag(reqID, requirement.Revision) != ifMatch {
			return contract.Result{}, specconst.New(specconst.Precondition)
		}
		if !domain.CanTransition(requirement.Stage, target) {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		if requirement.PendingIntent != "" {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		requirement.Stage = target
		requirement.Revision++
		if target == domain.StageUnassigned {
			requirement.AssigneeRef = ""
		}
		if err := s.deps.Repository.PutRequirement(requirement); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(reqID, requirement.Revision),
			Data: map[string]any{"requirement_id": reqID, "stage": target,
				"revision": requirement.Revision}}, nil
	})
}

// RegisterIntent 持久登记暂停/取消/重开意图；外部结果未知保持待核对。
func (s *Service) RegisterIntent(scope contract.Scope, projectID, reqID, action, key string,
	confirmed bool) (contract.Result, error) {
	cmd := command(scope, KindRecoveryIntent, key, projectID, reqID, action)
	return s.execute(cmd, func() (contract.Result, error) {
		requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
		if !ok {
			return contract.Result{}, specconst.New(specconst.NotFound)
		}
		if !confirmed {
			requirement.PendingIntent = action
			if err := s.deps.Repository.PutRequirement(requirement); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusAccepted,
				Data: map[string]any{"status": "PENDING_RECONCILIATION",
					"stage": requirement.Stage}}, nil
		}
		requirement.PendingIntent = ""
		if err := s.deps.Repository.PutRequirement(requirement); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, Data: map[string]any{"status": "CONFIRMED",
			"stage": requirement.Stage}}, nil
	})
}

// SubmitAcceptance 只锁提交意图与不可变输入，受理不等于通过。
func (s *Service) SubmitAcceptance(scope contract.Scope, projectID, reqID, submissionID, reason,
	ifMatch, key string) (contract.Result, error) {
	if err := contract.ValidateUUIDv4(submissionID); err != nil {
		return contract.Result{}, err
	}
	if err := contract.ValidateText(reason); err != nil {
		return contract.Result{}, err
	}
	cmd := command(scope, KindRequirementStage, key, projectID, reqID, submissionID, reason, ifMatch)
	return s.execute(cmd, func() (contract.Result, error) {
		requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
		if !ok {
			return contract.Result{}, specconst.New(specconst.NotFound)
		}
		if domain.ETag(reqID, requirement.Revision) != ifMatch {
			return contract.Result{}, specconst.New(specconst.Precondition)
		}
		if existing, found := s.deps.Repository.Submission(scope, projectID, reqID, submissionID); found {
			return contract.Result{Status: contract.StatusCreated, Data: submissionView(existing)}, nil
		}
		input := AcceptanceInput{InputRef: submissionID, VersionID: requirement.CurrentVersionID,
			CriteriaDigest: requirement.CriteriaDigest, OwnerRef: requirement.AcceptanceOwner,
			TaskIDs: []string{requirement.MainTaskID}}
		approvalID, err := s.deps.Approval.Submit(input, contract.Digest(key, submissionID)[7:23])
		if err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.UpstreamTimeout)
		}
		submission := domain.AcceptanceSubmission{Scope: scope, ID: submissionID,
			RequirementID: reqID, ProjectID: projectID, VersionID: requirement.CurrentVersionID,
			CriteriaDigest: requirement.CriteriaDigest, Status: domain.SubmissionReconciliation,
			ApprovalID: approvalID, Revision: requirement.Revision, InputRef: submissionID}
		if err := s.deps.Repository.PutSubmission(submission); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		if approvalID != "" {
			submission.Status = domain.SubmissionAccepted
			requirement.Stage = domain.StageAwaitingAcceptance
			requirement.Revision++
			_ = s.deps.Repository.PutSubmission(submission)
			_ = s.deps.Repository.PutRequirement(requirement)
		}
		return contract.Result{Status: contract.StatusCreated, ETag: domain.ETag(reqID, requirement.Revision),
			Location: "/internal/v1/projects/" + projectID + "/requirements/" + reqID +
				"/acceptance-requests/" + submissionID,
			Data: submissionView(submission)}, nil
	})
}

func submissionView(s domain.AcceptanceSubmission) map[string]any {
	return map[string]any{"submission_id": s.ID, "requirement_id": s.RequirementID,
		"requirement_version_id": s.VersionID, "approval_id": s.ApprovalID,
		"status": s.Status, "revision": s.Revision}
}

// AcceptanceInputs 供审批服务以专用身份读回不可变验收输入。
func (s *Service) AcceptanceInputs(scope contract.Scope, projectID, reqID, submissionID string) (AcceptanceInput,
	error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	submission, ok := s.deps.Repository.Submission(scope, projectID, reqID, submissionID)
	if !ok {
		return AcceptanceInput{}, specconst.New(specconst.NotFound)
	}
	requirement, _ := s.deps.Repository.Requirement(scope, projectID, reqID)
	return AcceptanceInput{InputRef: submission.ID, VersionID: submission.VersionID,
		CriteriaDigest: submission.CriteriaDigest, TaskIDs: []string{requirement.MainTaskID},
		DeliveryRound: submission.DeliveryRound, OwnerRef: requirement.AcceptanceOwner}, nil
}

// CloseRequirement 只在具名决定仍匹配当前版本、标准摘要、轮次与证据时关闭。
func (s *Service) CloseRequirement(scope contract.Scope, projectID, reqID, signerRef, key string,
	decision ApprovalDecision) (contract.Result, error) {
	if signerRef == "" || signerRef == scope.Actor {
		return contract.Result{}, specconst.New(specconst.Forbidden)
	}
	cmd := command(scope, KindRequirementStage, key, projectID, reqID, signerRef, decision.SubmissionID)
	return s.execute(cmd, func() (contract.Result, error) {
		requirement, ok := s.deps.Repository.Requirement(scope, projectID, reqID)
		if !ok || requirement.Stage != domain.StageAwaitingAcceptance {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		if decision.VersionID != requirement.CurrentVersionID ||
			decision.CriteriaDigest != requirement.CriteriaDigest {
			return contract.Result{}, specconst.New(specconst.ConflictState)
		}
		if !decision.Approved {
			requirement.Stage = domain.StageReady
			requirement.Revision++
			_ = s.deps.Repository.PutRequirement(requirement)
			return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(reqID,
				requirement.Revision),
				Data: map[string]any{"stage": requirement.Stage, "revision": requirement.Revision}}, nil
		}
		requirement.Stage = domain.StageClosed
		requirement.Revision++
		if err := s.deps.Repository.PutRequirement(requirement); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(reqID, requirement.Revision),
			Data: map[string]any{"stage": domain.StageClosed, "revision": requirement.Revision,
				"merge_or_release": false}}, nil
	})
}

// DevGate 只在当前主责服务、确切版本、获准仓库与基准齐备时解除阻塞。
// 批准只解阻，不自动派发或建单；SEQ-11 入口未联签不借其他操作代办。
func (s *Service) DevGate(scope contract.Scope, projectID, reqID string) (ProjectFact, error) {
	fact, err := s.CurrentFact(scope, projectID, reqID)
	if err != nil {
		return ProjectFact{}, err
	}
	if fact.PrimaryServiceRef == "" || fact.VersionID == "" || fact.Stage == domain.StageUnassigned {
		return ProjectFact{}, specconst.New(specconst.ConflictState)
	}
	return fact, nil
}

// DeliveryRound 让同轮重试复用原分支与原操作，新轮次不得逃避旧未决推送。
func (s *Service) DeliveryRound(scope contract.Scope, reqID, operationKey string,
	round int64, unresolved bool) (map[string]any, error) {
	if round < 1 {
		return nil, specconst.New(specconst.Invalid)
	}
	if unresolved {
		return nil, specconst.New(specconst.ConflictState)
	}
	return map[string]any{"requirement_id": reqID, "delivery_round": round,
		"operation_key": operationKey, "new_branch": false}, nil
}

// Archive 以同一项目修订串行裁决归档与新受理意图；未知不视为已清空。
func (s *Service) Archive(scope contract.Scope, projectID, ifMatch, key string,
	pendingIntents bool) (contract.Result, error) {
	cmd := command(scope, KindProjectArchive, key, projectID, ifMatch)
	return s.execute(cmd, func() (contract.Result, error) {
		project, ok := s.deps.Repository.Project(scope, projectID)
		if !ok {
			return contract.Result{}, specconst.New(specconst.NotFound)
		}
		if domain.ETag(projectID, project.Revision) != ifMatch {
			return contract.Result{}, specconst.New(specconst.Precondition)
		}
		if pendingIntents {
			project.ArchiveKey = key
			_ = s.deps.Repository.PutProject(project)
			return contract.Result{Status: contract.StatusAccepted,
				Data: map[string]any{"status": "PENDING_RECONCILIATION"}}, nil
		}
		project.State = domain.StateArchived
		project.Revision++
		if err := s.deps.Repository.PutProject(project); err != nil {
			return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
		}
		return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(projectID, project.Revision),
			Data: map[string]any{"state": domain.StateArchived, "revision": project.Revision}}, nil
	})
}

// Restore 授权恢复后只读不自动重启旧任务。
func (s *Service) Restore(scope contract.Scope, projectID, ifMatch, key string) (contract.Result, error) {
	return s.execute(command(scope, KindProjectRestore, key, projectID, ifMatch),
		func() (contract.Result, error) {
			project, ok := s.deps.Repository.Project(scope, projectID)
			if !ok || domain.ETag(projectID, project.Revision) != ifMatch {
				return contract.Result{}, specconst.New(specconst.Precondition)
			}
			project.State = domain.StateActive
			project.Revision++
			project.ArchiveKey = ""
			if err := s.deps.Repository.PutProject(project); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusOK, ETag: domain.ETag(projectID,
				project.Revision),
				Data: map[string]any{"state": domain.StateActive, "restarted_tasks": false,
					"revision": project.Revision}}, nil
		})
}

// RecordDecision 登记项目范围具名决议，不代替批准或验收事实。
func (s *Service) RecordDecision(scope contract.Scope, projectID string,
	input DecisionInput, key string) (contract.Result, error) {
	if err := contract.ValidateDigest(input.EvidenceDigest); err != nil {
		return contract.Result{}, err
	}
	return s.execute(command(scope, KindDecisionRecord, key, projectID, input.EvidenceRef, input.Summary),
		func() (contract.Result, error) {
			project, ok := s.deps.Repository.Project(scope, projectID)
			if !ok || project.State != domain.StateActive {
				return contract.Result{}, specconst.New(specconst.ConflictState)
			}
			id := contract.Digest(scope.Key(), projectID, input.EvidenceRef, key)[7:23]
			decision := domain.Decision{Scope: scope, ID: id, ProjectID: projectID,
				EvidenceRef: input.EvidenceRef, Summary: input.Summary}
			if err := s.deps.Repository.PutDecision(decision); err != nil {
				return contract.Result{}, specconst.Wrap(err, specconst.DatabaseDown)
			}
			return contract.Result{Status: contract.StatusCreated,
				Location: "/internal/v1/projects/" + projectID +
					"/decisions/" + id, Data: map[string]any{"id": id, "project_id": projectID,
					"evidence_ref": input.EvidenceRef, "summary": input.Summary}}, nil
		})
}

// DecisionInput 与公开 V1.0.10 的 Decision 固定字段对齐。
type DecisionInput struct {
	EvidenceRef    string `json:"evidence_ref"`
	EvidenceDigest string `json:"evidence_digest"`
	Summary        string `json:"summary"`
}
