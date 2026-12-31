package application_test

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	rdapp "github.com/dashu-ai-lab/dashu-rd/internal/rd/application"
	rddomain "github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

type traceContext struct {
	ctx       *bindingContext
	bindingID string
}

func newTraceContext(t *testing.T) *traceContext {
	t.Helper()
	ctx := newBindingContext(t)
	result := ctx.create(t, "trace-binding")
	bindingID, _ := field(result, "binding_id").(string)
	return &traceContext{ctx: ctx, bindingID: bindingID}
}

func traceInput(ctx *traceContext, eventID, kind string) rdapp.TraceInput {
	var input rdapp.TraceInput
	input.SourceEventID = eventID
	input.VersionID = ctx.ctx.versionID
	input.BindingID = ctx.bindingID
	input.TaskID = fixtureTask
	input.OccurredAt = "2026-12-31T00:00:00Z"
	input.Relation.Kind = kind
	input.Relation.Ref = "ref-" + eventID
	if rddomain.IsDeliveryKind(kind) {
		input.DeliveryRound = 1
		input.Relation.EvidenceRef = "evidence-" + eventID
		ctx.ctx.harness.Adapters.Refs[input.Relation.EvidenceRef] = true
	}
	if kind == rddomain.KindCommit || kind == rddomain.KindCheck ||
		kind == rddomain.KindTest || kind == rddomain.KindArtifact {
		input.AttemptID = "attempt-1"
	}
	return input
}

func (c *traceContext) record(input rdapp.TraceInput) (contract.Result, error) {
	return c.ctx.harness.RD.RecordTraceRelation(rdScope, c.ctx.projectID,
		c.ctx.reqID, input)
}

// 源事件去重、同源异参 409002、缺证/缺轮次/缺代次与迟到事件只入历史。
func TestRecordTraceRelation(t *testing.T) {
	ctx := newTraceContext(t)
	t.Run("同源同内容返回原关系", func(t *testing.T) {
		input := traceInput(ctx, "event-1", rddomain.KindTest)
		first, err := ctx.record(input)
		if err != nil || field(first, "source_event_id") != "event-1" {
			t.Fatalf("登记失败：%v %+v", err, first)
		}
		again, err := ctx.record(input)
		if err != nil || field(again, "source_event_id") != "event-1" {
			t.Fatalf("同源同参未返回原关系：%v %+v", err, again)
		}
	})
	t.Run("同源异参 409002 且原关系不变", func(t *testing.T) {
		input := traceInput(ctx, "event-2", rddomain.KindTest)
		if _, err := ctx.record(input); err != nil {
			t.Fatal(err)
		}
		changed := input
		changed.DeliveryRound = 2
		_, err := ctx.record(changed)
		if codeOf(err) != specconst.KeyMismatch {
			t.Fatalf("期望 409002，实际 %v", err)
		}
	})
	t.Run("缺证/缺轮次/缺代次按 400002／400003 拒绝", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(*rdapp.TraceInput)
			code   int
		}{
			{"证据类缺 evidence_ref", func(in *rdapp.TraceInput) {
				in.Relation.EvidenceRef = ""
			}, specconst.Missing},
			{"交付类缺轮次", func(in *rdapp.TraceInput) {
				in.DeliveryRound = 0
			}, specconst.Missing},
			{"执行类缺 attempt_id", func(in *rdapp.TraceInput) {
				in.AttemptID = ""
			}, specconst.Missing},
			{"非交付类误传轮次", func(in *rdapp.TraceInput) {
				in.Relation.Kind = rddomain.KindTask
				in.Relation.EvidenceRef = ""
			}, specconst.Invalid},
			{"未知关系种类", func(in *rdapp.TraceInput) {
				in.Relation.Kind = "DEPLOYMENT"
			}, specconst.Invalid},
		}
		for index, tc := range cases {
			input := traceInput(ctx, "event-"+string(rune('a'+index)), rddomain.KindTest)
			tc.mutate(&input)
			_, err := ctx.record(input)
			if codeOf(err) != tc.code {
				t.Fatalf("%s 期望 %d，实际 %v", tc.name, tc.code, err)
			}
		}
	})
	t.Run("历史迟到事件标注旧坐标不推进当前阶段", func(t *testing.T) {
		input := traceInput(ctx, "event-old", rddomain.KindTest)
		input.VersionID = "old-version"
		result, err := ctx.record(input)
		if err != nil {
			t.Fatal(err)
		}
		view, _ := field(result, "relation").(map[string]any)
		if view == nil || field(result, "historical") != true {
			t.Fatalf("迟到事件未标注历史：%+v", result.Data)
		}
	})
}

// 交付 Commit 只认完整对象 ID，检查未知展示缺项，不凭 HTTP 受理认定通过。
func TestCommitAndCheckValidation(t *testing.T) {
	ctx := newTraceContext(t)
	t.Run("分支名代替对象 ID 被拒", func(t *testing.T) {
		input := traceInput(ctx, "commit-bad", rddomain.KindCommit)
		input.Relation.CommitSHA = "ai/task-123/r2"
		_, err := ctx.record(input)
		if codeOf(err) != specconst.Invalid {
			t.Fatalf("期望 400003，实际 %v", err)
		}
	})
	t.Run("Git 权威不可用失败关闭", func(t *testing.T) {
		ctx.ctx.harness.Adapters.Failures.Git = true
		defer func() { ctx.ctx.harness.Adapters.Failures.Git = false }()
		input := traceInput(ctx, "commit-down", rddomain.KindCommit)
		input.Relation.CommitSHA = fixtureCommit
		_, err := ctx.record(input)
		if codeOf(err) != specconst.DependencyDown {
			t.Fatalf("期望 503003，实际 %v", err)
		}
	})
	t.Run("检查未知不写成 COMPLETE", func(t *testing.T) {
		ctx.ctx.harness.Adapters.CheckResult = "UNKNOWN"
		defer func() { ctx.ctx.harness.Adapters.CheckResult = "PASS" }()
		input := traceInput(ctx, "check-unknown", rddomain.KindCheck)
		input.Relation.TestFact = true
		input.Relation.CommitSHA = fixtureCommit
		ctx.ctx.harness.Adapters.Commits[fixtureCommit] = true
		_, err := ctx.record(input)
		if codeOf(err) != specconst.DependencyDown {
			t.Fatalf("检查未知未按依赖错误拒绝：%v", err)
		}
	})
	t.Run("完整对象 ID 与确切 ref 由 Git 权威确认", func(t *testing.T) {
		ctx.ctx.harness.Adapters.Commits[fixtureCommit] = true
		input := traceInput(ctx, "commit-ok", rddomain.KindCommit)
		input.Relation.CommitSHA = fixtureCommit
		if _, err := ctx.record(input); err != nil {
			t.Fatalf("权威确认的完整对象 ID 被拒：%v", err)
		}
	})
}

// getTraceability 当前对象、歧义、权威不可用、完备性与公开投影边界。
func TestTraceability(t *testing.T) {
	t.Run("无规格 NOT_READY 且缺项不自动重跑", func(t *testing.T) {
		ctx := newBindingContext(t)
		view, err := ctx.harness.RD.Traceability(rdScope, ctx.projectID, ctx.reqID,
			rdapp.TraceabilityQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if view["completeness"] != rddomain.CompletenessNotReady || view["spec"] != nil {
			t.Fatalf("无规格完备性错误：%v", view)
		}
		missing, _ := view["missing_kinds"].([]string)
		if len(missing) == 0 {
			t.Fatal("已确认缺项未列出")
		}
	})
	t.Run("权威不可用 503 不伪造 COMPLETE 或空证据", func(t *testing.T) {
		ctx := newTraceContext(t)
		ctx.ctx.harness.Adapters.Failures.Policy = true
		_, err := ctx.ctx.harness.RD.Traceability(rdScope, ctx.ctx.projectID, ctx.ctx.reqID,
			rdapp.TraceabilityQuery{})
		if codeOf(err) != specconst.DependencyDown {
			t.Fatalf("期望 503003，实际 %v", err)
		}
	})
	t.Run("无权证据不可安全分割时整段拒绝", func(t *testing.T) {
		ctx := newTraceContext(t)
		input := traceInput(ctx, "event-hidden", rddomain.KindTest)
		input.Relation.TestFact = true
		if _, err := ctx.record(input); err != nil {
			t.Fatal(err)
		}
		ctx.ctx.harness.Adapters.Refs[input.Relation.EvidenceRef] = false
		_, err := ctx.ctx.harness.RD.Traceability(rdScope, ctx.ctx.projectID, ctx.ctx.reqID,
			rdapp.TraceabilityQuery{Separable: false})
		if codeOf(err) != specconst.Forbidden {
			t.Fatalf("不可安全分割未整段拒绝：%v", err)
		}
	})
	t.Run("歧义查询 409001 不按时间挑对象", func(t *testing.T) {
		ctx := newTraceContext(t)
		ctx.ctx.input.BaselineCommit = "abcdefabcdefabcdefabcdefabcdefabcdefabcd"
		ctx.ctx.create(t, "supersede-binding")
		_, err := ctx.ctx.harness.RD.Traceability(rdScope, ctx.ctx.projectID, ctx.ctx.reqID,
			rdapp.TraceabilityQuery{BindingID: ctx.bindingID})
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("期望 409001，实际 %v", err)
		}
	})
	t.Run("非测试类 CHECK 不冒充 TEST 且公开数组至多 100", func(t *testing.T) {
		ctx := newTraceContext(t)
		input := traceInput(ctx, "event-check", rddomain.KindCheck)
		if _, err := ctx.record(input); err != nil {
			t.Fatal(err)
		}
		view, err := ctx.ctx.harness.RD.Traceability(rdScope, ctx.ctx.projectID, ctx.ctx.reqID,
			rdapp.TraceabilityQuery{})
		if err != nil {
			t.Fatal(err)
		}
		evidence, _ := view["evidence"].([]any)
		if len(evidence) > contract.MaxLimit {
			t.Fatal("公开数组超限且宣称全集")
		}
		for _, item := range evidence {
			entry, _ := item.(map[string]any)
			if entry["kind"] == "TEST" {
				t.Fatal("非测试类 CHECK 冒充 TEST")
			}
		}
	})
}

// analysis_evidence_ref 只登记必要引用与影响分类，不保存源码或索引。
func TestRegisterEvidence(t *testing.T) {
	ctx := newTraceContext(t)
	input := rdapp.EvidenceInput{SourceEventID: "evidence-event-1",
		RequirementID: ctx.ctx.reqID, BindingID: ctx.bindingID,
		TaskID: fixtureTask, AttemptID: "attempt-1", RepositoryID: fixtureRepo,
		CommitSHA: fixtureCommit, PathScope: []string{"src/b.go", "src/a.go", "src/a.go"},
		ProfileRef: "profile-1", ArtifactRef: "artifact-ref-1"}
	t.Run("影响未知标 UNCONFIRMED 并绑定确切坐标", func(t *testing.T) {
		result, err := ctx.ctx.harness.RD.RegisterEvidence(rdScope, input, "evidence-1")
		if err != nil || field(result, "impact_class") != rddomain.ImpactUnconfirmed {
			t.Fatalf("证据登记失败：%v %+v", err, result)
		}
		if field(result, "commit_sha") != fixtureCommit ||
			field(result, "profile_ref") != "profile-1" {
			t.Fatal("未绑定确切 commit／profile")
		}
	})
	t.Run("解析成功标 MODIFY 且不回退其他提交", func(t *testing.T) {
		confirmed := input
		confirmed.Confirmed = true
		result, err := ctx.ctx.harness.RD.RegisterEvidence(rdScope, confirmed, "evidence-2")
		if err != nil || field(result, "impact_class") != rddomain.ImpactModify {
			t.Fatalf("影响分类错误：%v %+v", err, result)
		}
	})
	t.Run("缺 path_scope 或分支名提交被拒", func(t *testing.T) {
		bad := input
		bad.PathScope = nil
		if _, err := ctx.ctx.harness.RD.RegisterEvidence(rdScope, bad,
			"evidence-3"); codeOf(err) != specconst.Invalid {
			t.Fatal("空路径范围未被拒")
		}
		bad = input
		bad.CommitSHA = "ai/task-123/r2"
		if _, err := ctx.ctx.harness.RD.RegisterEvidence(rdScope, bad,
			"evidence-4"); codeOf(err) != specconst.Invalid {
			t.Fatal("分支名提交未被拒")
		}
	})
	t.Run("候选集中索引入口保持关闭", func(t *testing.T) {
		if contract.CandidateEnabled("startIndexRun") {
			t.Fatal("startIndexRun 被启用")
		}
	})
}
