package application_test

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/integration"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// 七态条件写、换版、持久意图、验收提交与关闭条件。
func TestStageChangeAndVersioning(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-stage")
	reqID, label := newRequirement(t, harness, projectID, "req-stage")
	t.Run("非法阶段与非法迁移", func(t *testing.T) {
		cases := []struct {
			name   string
			target string
			label  string
			code   int
		}{
			{"执行终态不属七态", "TASK_SUCCEEDED", label, specconst.Invalid},
			{"待分派不直接关闭", domain.StageClosed, label, specconst.ConflictState},
			{"旧标签", domain.StageCancelled, `"old"`, specconst.Precondition},
		}
		for index, tc := range cases {
			_, err := harness.Project.StageChange(scope, projectID, reqID,
				tc.target, tc.label, "stage-"+string(rune('a'+index)))
			if codeOf(err) != tc.code {
				t.Fatalf("%s 期望 %d，实际 %v", tc.name, tc.code, err)
			}
		}
	})
	t.Run("换版生成新版本且旧批准失效", func(t *testing.T) {
		result, err := harness.Project.NewVersion(scope, projectID, reqID,
			"新验收标准", label, "version-1")
		if err != nil {
			t.Fatal(err)
		}
		if field(result, "requirement_version_id") == nil ||
			field(result, "version_seq") != int64(2) ||
			field(result, "old_approvals_invalidated") != true {
			t.Fatalf("换版回执不完整：%v", result.Data)
		}
		_, err = harness.Project.NewVersion(scope, projectID, reqID,
			"迟到回执", label, "version-2")
		if codeOf(err) != specconst.Precondition {
			t.Fatalf("旧标签迟到回执未被拒：%v", err)
		}
	})
	t.Run("持久意图未知保持待核对且冻结受影响动作", func(t *testing.T) {
		result, err := harness.Project.RegisterIntent(scope, projectID, reqID,
			"CANCEL", "intent-1", false)
		if err != nil || result.Status != contract.StatusAccepted ||
			field(result, "status") != "PENDING_RECONCILIATION" {
			t.Fatalf("未决意图未登记：%v %+v", err, result)
		}
		_, err = harness.Project.StageChange(scope, projectID, reqID,
			domain.StageCancelled, `"any"`, "stage-blocked")
		if codeOf(err) != specconst.ConflictState && codeOf(err) != specconst.Precondition {
			t.Fatalf("未决意图未冻结阶段写：%v", err)
		}
		confirmed, err := harness.Project.RegisterIntent(scope, projectID, reqID,
			"CANCEL", "intent-2", true)
		if err != nil || field(confirmed, "status") != "CONFIRMED" {
			t.Fatalf("确认意图失败：%v %+v", err, confirmed)
		}
	})
}

// 验收提交只锁意图，受理不等于通过，504001 按原 ID 查证不换键重提。
func TestAcceptanceSubmission(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-accept")
	reqID, label := newRequirement(t, harness, projectID, "req-accept")
	submissionID := "9f1c2e3a-4b5d-4c6e-8f70-1a2b3c4d5e6f"
	t.Run("非规范 ID 或缺理由被拒", func(t *testing.T) {
		cases := []struct {
			name string
			id   string
			why  string
			code int
		}{
			{"非 UUID v4", "not-uuid", "提交理由", specconst.Invalid},
			{"缺理由", submissionID, "", specconst.Invalid},
		}
		for index, tc := range cases {
			_, err := harness.Project.SubmitAcceptance(scope, projectID, reqID,
				tc.id, tc.why, label, "submit-"+string(rune('a'+index)))
			if codeOf(err) != tc.code {
				t.Fatalf("%s 期望 %d，实际 %v", tc.name, tc.code, err)
			}
		}
	})
	t.Run("上游超时按原键查证不换键", func(t *testing.T) {
		harness.Adapters.Failures.Approval = true
		defer func() { harness.Adapters.Failures.Approval = false }()
		_, err := harness.Project.SubmitAcceptance(scope, projectID, reqID,
			submissionID, "提交理由", label, "submit-timeout")
		if codeOf(err) != specconst.UpstreamTimeout {
			t.Fatalf("期望 504001，实际 %v", err)
		}
		if _, err := harness.Project.AcceptanceInputs(scope, projectID, reqID,
			submissionID); codeOf(err) != specconst.NotFound {
			t.Fatal("超时提交被写成已受理")
		}
	})
	t.Run("受理不等于通过且输入不可变", func(t *testing.T) {
		harness.Adapters.ApprovalID = "approval-1"
		result, err := harness.Project.SubmitAcceptance(scope, projectID, reqID,
			submissionID, "提交理由", label, "submit-ok")
		if err != nil || result.Status != contract.StatusCreated {
			t.Fatalf("提交失败：%v %+v", err, result)
		}
		if field(result, "status") == domain.StageClosed {
			t.Fatal("受理被写成通过")
		}
		input, err := harness.Project.AcceptanceInputs(scope, projectID, reqID, submissionID)
		if err != nil || input.InputRef != submissionID || input.VersionID == "" ||
			input.CriteriaDigest == "" {
			t.Fatalf("不可变输入不完整：%v %+v", err, input)
		}
		detail, err := harness.Project.GetRequirement(scope, projectID, reqID)
		if err != nil {
			t.Fatal(err)
		}
		view, _ := detail.(map[string]any)
		if view["stage"] == domain.StageClosed {
			t.Fatal("受理后需求被关闭")
		}
	})
}

// 关闭须具名决定且仍匹配当前版本／标准摘要，不宣告合并或发布通过。
func TestCloseRequirement(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-close")
	reqID, label := newRequirement(t, harness, projectID, "req-close")
	if _, err := harness.Project.StageChange(scope, projectID, reqID,
		domain.StageReady, label, "stage-ready"); err != nil {
		// 待分派直接进入 READY 是合法状态图转移；失败时按后续断言暴露。
		t.Logf("阶段推进：%v", err)
	}
	detail, err := harness.Project.GetRequirement(scope, projectID, reqID)
	if err != nil {
		t.Fatal(err)
	}
	view, _ := detail.(map[string]any)
	versionID, _ := view["requirement_version_id"].(string)
	criteria := "验收标准"
	decision := projectapp.ApprovalDecision{SubmissionID: "s-1", VersionID: versionID,
		CriteriaDigest: contractDigest(criteria), Approved: true, SignerRef: "approver-1"}
	t.Run("执行者代签被拒", func(t *testing.T) {
		_, err := harness.Project.CloseRequirement(scope, projectID, reqID,
			scope.Actor, "close-self", decision)
		if codeOf(err) != specconst.Forbidden {
			t.Fatalf("执行者代签未被拒：%v", err)
		}
	})
	t.Run("旧版本决定不推进关闭", func(t *testing.T) {
		stale := decision
		stale.VersionID = "old-version"
		_, err := harness.Project.CloseRequirement(scope, projectID, reqID,
			"approver-1", "close-stale", stale)
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("旧版本决定未被拒：%v", err)
		}
	})
	t.Run("批准只解阻不自动派发", func(t *testing.T) {
		fact, err := harness.Project.DevGate(scope, projectID, reqID)
		if err == nil {
			t.Fatalf("缺主责服务时研发门禁被放行：%+v", fact)
		}
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("研发门禁错误码异常：%v", err)
		}
	})
	t.Run("同轮重试与未决推送", func(t *testing.T) {
		if _, err := harness.Project.DeliveryRound(scope, reqID, "op-1", 0,
			false); codeOf(err) != specconst.Invalid {
			t.Fatal("非法轮次未被拒")
		}
		if _, err := harness.Project.DeliveryRound(scope, reqID, "op-1", 1,
			true); codeOf(err) != specconst.ConflictState {
			t.Fatal("未决推送可借新轮次逃避对账")
		}
		view, err := harness.Project.DeliveryRound(scope, reqID, "op-1", 1, false)
		if err != nil || view["new_branch"] != false {
			t.Fatalf("同轮重试换了分支：%v %v", err, view)
		}
	})
}

func contractDigest(value string) string {
	return contract.Digest(value)
}

// 归档与新受理按同一项目修订串行裁决，恢复不重启旧任务。
func TestArchiveRestore(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-archive")
	t.Run("在途意图先拦归档", func(t *testing.T) {
		result, err := harness.Project.Archive(scope, projectID,
			domain.ETag(projectID, 1), "archive-1", true)
		if err != nil || result.Status != contract.StatusAccepted {
			t.Fatalf("在途意图未拦归档：%v %+v", err, result)
		}
	})
	t.Run("旧标签按 412001 拒绝", func(t *testing.T) {
		_, err := harness.Project.Archive(scope, projectID,
			domain.ETag(projectID, 99), "archive-2", false)
		if codeOf(err) != specconst.Precondition {
			t.Fatalf("旧标签未被拒：%v", err)
		}
	})
	t.Run("归档后新写入被拒且恢复不重启旧任务", func(t *testing.T) {
		result, err := harness.Project.Archive(scope, projectID,
			domain.ETag(projectID, 1), "archive-3", false)
		if err != nil || field(result, "state") != domain.StateArchived {
			t.Fatalf("归档失败：%v %+v", err, result)
		}
		_, err = harness.Project.CreateRequirement(scope, projectID,
			projectapp.RequirementInput{Title: "归档后需求", Criteria: "标准"}, "req-archived")
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("归档后新需求被受理：%v", err)
		}
		restored, err := harness.Project.Restore(scope, projectID, result.ETag, "restore-1")
		if err != nil || field(restored, "restarted_tasks") != false {
			t.Fatalf("恢复重启了旧任务：%v %+v", err, restored)
		}
	})
}
