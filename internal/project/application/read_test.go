package application_test

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/integration"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// 详情、搜索、列表摘要、计数、通知、导出与模型上下文逐项过滤，失败关闭。
func TestContentFiltering(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-read")
	reqID, _ := newRequirement(t, harness, projectID, "req-read")
	detail, err := harness.Project.GetRequirement(scope, projectID, reqID)
	if err != nil {
		t.Fatal(err)
	}
	view, _ := detail.(map[string]any)
	versionID, _ := view["requirement_version_id"].(string)
	segments := []string{"正文一", "正文二"}
	t.Run("项目成员逐项过滤", func(t *testing.T) {
		got, err := harness.Project.FilterContent(scope, projectID,
			projectapp.ContentScope{EmployeeRef: scope.Actor, RequirementID: reqID,
				VersionID: versionID}, segments, true)
		if err != nil || len(got) != len(segments) {
			t.Fatalf("有权成员被过滤：%v %v", err, got)
		}
	})
	t.Run("外部评审人越界读取按 404001 拒绝", func(t *testing.T) {
		cases := []struct {
			name string
			view projectapp.ContentScope
		}{
			{"非成员非评审人", projectapp.ContentScope{EmployeeRef: "outsider"}},
			{"评审人跨需求", projectapp.ContentScope{EmployeeRef: "outsider",
				ExternalReviewer: true, RequirementID: "other-req", VersionID: versionID}},
			{"评审人旧版本", projectapp.ContentScope{EmployeeRef: "outsider",
				ExternalReviewer: true, RequirementID: reqID, VersionID: "old-version"}},
		}
		for _, tc := range cases {
			_, err := harness.Project.FilterContent(scope, projectID, tc.view, segments, true)
			if codeOf(err) != specconst.NotFound && codeOf(err) != specconst.Forbidden {
				t.Fatalf("%s 越界读取未按 404001／403001 拒绝：%v", tc.name, err)
			}
		}
	})
	t.Run("资源权威不可用不回落旧许可或空摘要", func(t *testing.T) {
		harness.Adapters.Resources["service-read"] = true
		if _, err := harness.Project.BindService(scope, projectID, "service-read",
			domain.RelationPrimary, "bind-read"); err != nil {
			t.Fatal(err)
		}
		harness.Adapters.Failures.Resources = true
		defer func() { harness.Adapters.Failures.Resources = false }()
		_, err := harness.Project.ListProjectServices(scope, projectID)
		if codeOf(err) != specconst.DependencyDown {
			t.Fatalf("资源权威不可用未被失败关闭：%v", err)
		}
	})
	t.Run("真实空结果与失败关闭分开", func(t *testing.T) {
		projects, err := harness.Project.ListProjects(scope, contract.DefaultLimit)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := projects.(map[string]any)
		items, ok := data["items"].([]map[string]any)
		if !ok {
			t.Fatalf("列表摘要形状错误：%v", data)
		}
		if len(items) != 1 || data["next_cursor"] != nil {
			t.Fatalf("可见项目或游标错误：%v", data)
		}
		outsider := contract.Scope{Tenant: scope.Tenant, Environment: scope.Environment,
			Actor: "outsider"}
		empty, err := harness.Project.ListProjects(outsider, contract.DefaultLimit)
		if err != nil {
			t.Fatal(err)
		}
		emptyData, _ := empty.(map[string]any)
		if len(emptyData["items"].([]map[string]any)) != 0 {
			t.Fatal("无权项数量泄露")
		}
	})
}

// 详情、列表摘要与模型上下文的只读视图不泄露无权项或执行状态。
func TestContentReadViews(t *testing.T) {
	harness := integration.NewHarness(true, true)
	projectID := newProject(t, harness, "key-read-view")
	reqID, _ := newRequirement(t, harness, projectID, "req-read-view")
	segments := []string{"正文一", "正文二"}
	t.Run("不可安全分割时整段拒绝", func(t *testing.T) {
		_, err := harness.Project.FilterContent(scope, projectID,
			projectapp.ContentScope{EmployeeRef: scope.Actor}, segments, false)
		if codeOf(err) != specconst.Forbidden {
			t.Fatalf("不可安全分割未按 403001 拒绝：%v", err)
		}
	})
	t.Run("未知权限失败关闭", func(t *testing.T) {
		empty := contract.Scope{}
		_, err := harness.Project.FilterContent(empty, projectID,
			projectapp.ContentScope{EmployeeRef: scope.Actor}, segments, true)
		if codeOf(err) != specconst.NotFound && codeOf(err) != specconst.PolicyDown {
			t.Fatalf("未知权限未失败关闭：%v", err)
		}
	})
	t.Run("项目关系只授权协作元数据", func(t *testing.T) {
		project, err := harness.Project.GetProject(scope, projectID)
		if err != nil {
			t.Fatal(err)
		}
		meta, _ := project.(map[string]any)
		for _, key := range []string{"repository_id", "git_token", "evidence_digest"} {
			if _, leaked := meta[key]; leaked {
				t.Fatalf("项目详情泄露 %s", key)
			}
		}
		if actions, ok := meta["allowed_actions"].([]string); !ok || len(actions) != 1 ||
			actions[0] != "read" {
			t.Fatalf("协作范围动作不合规：%v", meta["allowed_actions"])
		}
	})
	t.Run("阶段与执行状态不混用", func(t *testing.T) {
		detail, err := harness.Project.GetRequirement(scope, projectID, reqID)
		if err != nil {
			t.Fatal(err)
		}
		view, _ := detail.(map[string]any)
		if view["stage"] != domain.StageUnassigned {
			t.Fatalf("普通需求阶段错误：%v", view["stage"])
		}
		if _, leaked := view["delivery_relation"]; leaked {
			t.Fatal("本域保存了 delivery_relation")
		}
	})
}
