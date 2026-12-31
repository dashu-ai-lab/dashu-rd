package application_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/integration"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

var scope = contract.Scope{Tenant: "tenant-1", Environment: "env-1", Actor: "actor-1"}

func codeOf(err error) int {
	code, _, _ := specconst.CodeOf(err)
	return code
}

func field(result contract.Result, name string) any {
	view, ok := result.Data.(map[string]any)
	if !ok {
		return nil
	}
	return view[name]
}

func newProject(t *testing.T, harness *integration.Harness, key string) string {
	t.Helper()
	result, err := harness.Project.CreateProject(scope,
		projectapp.CreateProjectInput{Name: "项目一", TeamRef: "team-1"}, key)
	if err != nil {
		t.Fatalf("建档失败：%v", err)
	}
	id, _ := field(result, "project_id").(string)
	if id == "" || result.Status != contract.StatusCreated {
		t.Fatalf("建档回执不完整：%+v", result)
	}
	return id
}

func newRequirement(t *testing.T, harness *integration.Harness, projectID, key string) (string, string) {
	t.Helper()
	result, err := harness.Project.CreateRequirement(scope, projectID,
		projectapp.RequirementInput{Title: "需求标题", Criteria: "验收标准"}, key)
	if err != nil {
		t.Fatalf("需求建档失败：%v", err)
	}
	id, _ := field(result, "requirement_id").(string)
	return id, result.ETag
}

// 建档同事务写项目与唯一 OWNER，项目名不作幂等键，丢响应按原键恢复。
func TestCreateProject(t *testing.T) {
	harness := integration.NewHarness(true, true)
	t.Run("201 四字段与唯一 OWNER", func(t *testing.T) {
		result, err := harness.Project.CreateProject(scope,
			projectapp.CreateProjectInput{Name: "项目一", TeamRef: "team-1"}, "key-1")
		if err != nil || result.Status != contract.StatusCreated {
			t.Fatalf("建档失败：%v", err)
		}
		if field(result, "my_role") != domain.RoleOwner || field(result, "revision") != 1 {
			t.Fatalf("回执缺唯一 OWNER 或修订：%v", result.Data)
		}
		if field(result, "task_id") != nil || field(result, "approval_id") != nil {
			t.Fatal("建档产生任务或送审副作用")
		}
		id, _ := field(result, "project_id").(string)
		if !strings.HasSuffix(result.Location, "/internal/v1/projects/"+id) {
			t.Fatalf("Location 不可查：%s", result.Location)
		}
		project, err := harness.Project.GetProject(scope, id)
		if err != nil || project == nil {
			t.Fatalf("项目未持久化：%v", err)
		}
	})
	t.Run("表单预选负责人被拒", func(t *testing.T) {
		_, err := harness.Project.CreateProject(scope, projectapp.CreateProjectInput{
			Name: "项目二", TeamRef: "team-1", AssigneeRef: "employee-2"}, "key-2")
		if codeOf(err) != specconst.InvalidFormat {
			t.Fatalf("期望 400001，实际 %v", err)
		}
	})
	t.Run("项目名不作幂等键且原键恢复同一 id", func(t *testing.T) {
		input := projectapp.CreateProjectInput{Name: "同名项目", TeamRef: "team-1"}
		first, err := harness.Project.CreateProject(scope, input, "key-a")
		if err != nil {
			t.Fatal(err)
		}
		again, err := harness.Project.CreateProject(scope, input, "key-a")
		if err != nil || field(again, "project_id") != field(first, "project_id") {
			t.Fatalf("丢响应未按原键恢复：%v %+v", err, again)
		}
		other, err := harness.Project.CreateProject(scope, input, "key-b")
		if err != nil || field(other, "project_id") == field(first, "project_id") {
			t.Fatal("项目名被当作幂等键")
		}
	})
	t.Run("目录权威不可用失败关闭", func(t *testing.T) {
		harness.Adapters.Failures.Directory = true
		defer func() { harness.Adapters.Failures.Directory = false }()
		_, err := harness.Project.CreateProject(scope,
			projectapp.CreateProjectInput{Name: "项目三", TeamRef: "team-1"}, "key-3")
		if codeOf(err) != specconst.Forbidden {
			t.Fatalf("期望 403001，实际 %v", err)
		}
	})
}

// 名册角色、原子移交、逐项回执与移除后的失效接管。
func TestMemberRoles(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-member")
	harness.Adapters.Members["employee-2"] = true
	harness.Adapters.Members["employee-3"] = true
	t.Run("ADMIN 不得提权", func(t *testing.T) {
		if _, err := harness.Project.AddMember(scope, projectID, "employee-2",
			domain.RoleAdmin, "add-admin"); err != nil {
			t.Fatal(err)
		}
		admin := contract.Scope{Tenant: scope.Tenant, Environment: scope.Environment,
			Actor: "employee-2"}
		_, err := harness.Project.AddMember(admin, projectID, "employee-3",
			domain.RoleAdmin, "escalate")
		if codeOf(err) != specconst.Forbidden {
			t.Fatalf("ADMIN 提权未被拒：%v", err)
		}
	})
	t.Run("直接移除或降级唯一 OWNER 被拒", func(t *testing.T) {
		_, err := harness.Project.RemoveMember(scope, projectID, scope.Actor, "remove-owner")
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("唯一 OWNER 可被直接移除：%v", err)
		}
	})
	t.Run("移除成员暂停在途委托且不自动换人", func(t *testing.T) {
		result, err := harness.Project.RemoveMember(scope, projectID,
			"employee-2", "remove-member")
		if err != nil || field(result, "suspended_delegations") != true {
			t.Fatalf("移除未按回执暂停委托：%v %+v", err, result)
		}
		if _, err := harness.Project.GetProject(scope, projectID); err != nil {
			t.Fatal("移除后 OWNER 自身读取异常")
		}
	})
	t.Run("移交需同租户有效成员", func(t *testing.T) {
		_, err := harness.Project.TransferOwner(scope, projectID, "unknown", "transfer-bad")
		if codeOf(err) != specconst.Forbidden {
			t.Fatal("非有效成员可接管 OWNER")
		}
		result, err := harness.Project.TransferOwner(scope, projectID,
			"employee-3", "transfer-ok")
		if err != nil || field(result, "owner_ref") != "employee-3" {
			t.Fatalf("原子移交失败：%v %+v", err, result)
		}
	})
}

// SERVICE 关系、主责唯一、旧标签与条件解绑不删除资源或历史。
func TestServiceBindings(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-binding")
	harness.Adapters.Resources["service-1"] = true
	harness.Adapters.Resources["service-2"] = true
	first, err := harness.Project.BindService(scope, projectID, "service-1",
		domain.RelationPrimary, "bind-1")
	if err != nil {
		t.Fatal(err)
	}
	bindingID, _ := field(first, "binding_id").(string)
	t.Run("第二个 PRIMARY 返回 409001", func(t *testing.T) {
		_, err := harness.Project.BindService(scope, projectID, "service-2",
			domain.RelationPrimary, "bind-2")
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("第二个主责服务未被拒：%v", err)
		}
	})
	t.Run("旧标签 412001 且当前标签可解绑", func(t *testing.T) {
		_, err := harness.Project.UnbindService(scope, projectID, bindingID,
			`"binding-old"`, "unbind-bad")
		if codeOf(err) != specconst.Precondition {
			t.Fatalf("过期标签未按 412001 拒绝：%v", err)
		}
		result, err := harness.Project.UnbindService(scope, projectID, bindingID,
			domain.ETag(bindingID, 1), "unbind-ok")
		if err != nil || field(result, "removed") != true {
			t.Fatalf("解绑失败：%v %+v", err, result)
		}
		if _, err := harness.Project.GetServiceBinding(scope, projectID, bindingID); err != nil {
			t.Fatal("解绑后历史引用回读不可用")
		}
	})
	t.Run("关系不授予源码或环境权限", func(t *testing.T) {
		result, err := harness.Project.BindService(scope, projectID, "service-2",
			domain.RelationDependency, "bind-3")
		if codeOf(err) != specconst.ConflictState {
			// 主责已解绑，DEPENDENCY 允许建立；两种结果都不应泄露权限字段。
			if err != nil {
				t.Fatalf("关系建立异常：%v", err)
			}
		}
		view, _ := result.Data.(map[string]any)
		for _, key := range []string{"repository_id", "environment_ref", "acl", "git_token"} {
			if _, leaked := view[key]; leaked {
				t.Fatalf("关系回执泄露 %s", key)
			}
		}
	})
}

// 需求建档、不可变首版、独立分派键、并发抢派与原回执查证。
func TestRequirementCreateAndAssign(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-req")
	harness.Adapters.Members["employee-2"] = true
	if _, err := harness.Project.AddMember(scope, projectID, "employee-2",
		domain.RoleMember, "add-2"); err != nil {
		t.Fatal(err)
	}
	t.Run("建档不接收负责人且不返回 task_id", func(t *testing.T) {
		_, err := harness.Project.CreateRequirement(scope, projectID,
			projectapp.RequirementInput{Title: "需求", Criteria: "标准",
				AssigneeRef: "employee-2"}, "req-bad")
		if codeOf(err) != specconst.InvalidFormat {
			t.Fatal("表单预选负责人未被拒")
		}
		result, err := harness.Project.CreateRequirement(scope, projectID,
			projectapp.RequirementInput{Title: "需求", Criteria: "标准"}, "req-1")
		if err != nil || result.Status != contract.StatusCreated || result.ETag == "" {
			t.Fatalf("建档失败：%v %+v", err, result)
		}
		if field(result, "task_id") != nil || field(result, "assignee_employee_id") != nil {
			t.Fatal("建档返回负责人或任务")
		}
		if field(result, "requirement_version_id") == nil || field(result, "revision") != 1 {
			t.Fatal("首版不可变版本或修订缺失")
		}
	})
	t.Run("独立键、UUID v4、旧标签与同键异参", func(t *testing.T) {
		reqID, label := newRequirement(t, harness, projectID, "req-2")
		input := projectapp.AssignmentInput{ID: "9f1c2e3a-4b5d-4c6e-8f70-1a2b3c4d5e6f",
			AssigneeRef: "employee-2", Reason: "首次分派理由"}
		_, err := harness.Project.Assign(scope, projectID, reqID, input, `"old"`, "assign-1")
		if codeOf(err) != specconst.Precondition {
			t.Fatalf("旧标签未按 412001 拒绝：%v", err)
		}
		bad := input
		bad.ID = "不是 UUID"
		_, err = harness.Project.Assign(scope, projectID, reqID, bad, label, "assign-2")
		if codeOf(err) != specconst.Invalid {
			t.Fatalf("非 UUID v4 未被拒：%v", err)
		}
		result, err := harness.Project.Assign(scope, projectID, reqID, input, label, "assign-3")
		if err != nil {
			t.Fatal(err)
		}
		changed := input
		changed.Reason = "改派理由"
		_, err = harness.Project.Assign(scope, projectID, reqID, changed, label, "assign-3")
		if codeOf(err) != specconst.KeyMismatch {
			t.Fatalf("同键异参未按 409002 拒绝：%v", err)
		}
		receipt, err := harness.Project.AssignmentReceipt(scope, projectID, reqID, input.ID)
		if err != nil || receipt == nil {
			t.Fatalf("原分派 ID 查证失败：%v", err)
		}
		if field(result, "assignee_employee_id") != "employee-2" {
			t.Fatal("回执负责人不符")
		}
	})
}

// 并发分派：两个 assignment_id 只有一次成功，另一按冲突拒绝。
func TestConcurrentAssignment(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-concurrent")
	harness.Adapters.Members["employee-2"] = true
	if _, err := harness.Project.AddMember(scope, projectID, "employee-2",
		domain.RoleMember, "add-2"); err != nil {
		t.Fatal(err)
	}
	result, err := harness.Project.CreateRequirement(scope, projectID,
		projectapp.RequirementInput{Title: "并发需求", Criteria: "验收标准"}, "req-concurrent")
	if err != nil {
		t.Fatal(err)
	}
	reqID, _ := field(result, "requirement_id").(string)
	inputs := []projectapp.AssignmentInput{
		{ID: "9f1c2e3a-4b5d-4c6e-8f70-1a2b3c4d5e6f",
			AssigneeRef: "employee-2", Reason: "首次分派理由"},
		{ID: "1a2b3c4d-5e6f-4708-8abc-1a2b3c4d5e6f",
			AssigneeRef: "employee-2", Reason: "并发分派理由"},
	}
	var wait sync.WaitGroup
	codes := make(chan int, len(inputs))
	for index, input := range inputs {
		wait.Add(1)
		go func(index int, input projectapp.AssignmentInput) {
			defer wait.Done()
			_, err := harness.Project.Assign(scope, projectID, reqID, input, result.ETag,
				"assign-key-"+string(rune('a'+index)))
			if err == nil {
				codes <- 0
				return
			}
			codes <- codeOf(err)
		}(index, input)
	}
	wait.Wait()
	close(codes)
	successes := 0
	for code := range codes {
		if code == 0 {
			successes++
		} else if code != specconst.ConflictState && code != specconst.Precondition {
			t.Fatalf("并发拒绝码异常：%d", code)
		}
	}
	if successes != 1 {
		t.Fatalf("双人并发抢派成功 %d 次，期望恰 1 次", successes)
	}
	detail, err := harness.Project.GetRequirement(scope, projectID, reqID)
	if err != nil {
		t.Fatalf("需求详情不可读：%v", err)
	}
	view, _ := detail.(map[string]any)
	if view["stage"] != domain.StageReady || view["revision"] != int64(2) {
		t.Fatalf("分派后阶段或修订错误：%v", view)
	}
}
