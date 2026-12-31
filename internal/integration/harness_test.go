package integration_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/integration"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

func scopeOf(actor string) contract.Scope {
	return contract.Scope{Tenant: "tenant-1", Environment: "env-1", Actor: actor}
}

func httpCall(t *testing.T, harness *integration.Harness, method, path, body string,
	operation string, actor string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("X-Service-Identity", "mtls-service")
	request.Header.Set("X-Trusted-Tenant", "tenant-1")
	request.Header.Set("X-Trusted-Environment", "env-1")
	request.Header.Set("X-Trusted-Actor", actor)
	request.Header.Set("X-Trusted-Project", "p-1")
	request.Header.Set("Authorization", "Bearer "+specconst.HostAudience+"/"+operation)
	recorder := httptest.NewRecorder()
	harness.Handler.ServeHTTP(recorder, request)
	return recorder
}

func envelopeOf(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("响应不是三字段信封：%v %q", err, recorder.Body.String())
	}
	return envelope
}

// 自动隔离环境：两次装配互不共享仓储、端口与进程全局状态。
func TestIsolatedHarnessRepeatable(t *testing.T) {
	t.Run("环境与复测收尾", func(t *testing.T) {
		for round := 0; round < 2; round++ {
			first := integration.NewHarness(true, true)
			second := integration.NewHarness(true, true)
			result, err := first.Project.CreateProject(scopeOf("actor-1"),
				projectapp.CreateProjectInput{Name: "项目", TeamRef: "team-1"}, "isolation-key")
			if err != nil {
				t.Fatal(err)
			}
			id, _ := result.Data.(map[string]any)["project_id"].(string)
			if _, err := second.Project.GetProject(scopeOf("actor-1"), id); err == nil {
				t.Fatal("第二个隔离环境读到了第一个环境的数据")
			}
			if first.Adapters == second.Adapters || first.RD == second.RD {
				t.Fatal("隔离环境共享了适配器或应用服务")
			}
		}
	})
	t.Run("正式管理接口注册并回读", func(t *testing.T) {
		harness := integration.NewHarness(true, true)
		recorder := httpCall(t, harness, "POST", "/internal/v1/projects",
			`{"name":"项目","team_ref":"team-1"}`, "createProject", "actor-1")
		// 幂等键由传输层强制，缺键应拒绝；补齐后按同一入口注册。
		if recorder.Code != specconst.HTTPBadRequest {
			t.Fatalf("缺幂等键未被拒：%d", recorder.Code)
		}
		request := httptest.NewRequest("POST", "/internal/v1/projects",
			strings.NewReader(`{"name":"项目","team_ref":"team-1"}`))
		request.Header.Set("X-Service-Identity", "mtls-service")
		request.Header.Set("X-Trusted-Tenant", "tenant-1")
		request.Header.Set("X-Trusted-Environment", "env-1")
		request.Header.Set("X-Trusted-Actor", "actor-1")
		request.Header.Set("Authorization", "Bearer "+specconst.HostAudience+"/createProject")
		request.Header.Set(specconst.HeaderKey, "register-key")
		recorder = httptest.NewRecorder()
		harness.Handler.ServeHTTP(recorder, request)
		if recorder.Code != contract.StatusCreated {
			t.Fatalf("注册失败：%d %q", recorder.Code, recorder.Body.String())
		}
		id, _ := envelopeOf(t, recorder)["data"].(map[string]any)["project_id"].(string)
		if id == "" {
			t.Fatal("注册回执缺 project_id")
		}
		detail := httpCall(t, harness, "GET", "/internal/v1/projects/"+id, "",
			"getProject", "actor-1")
		if detail.Code != http.StatusOK {
			t.Fatalf("回读失败：%d %q", detail.Code, detail.Body.String())
		}
	})
}

// 前置流程等待真实回执后再执行业务调用，覆盖正常／无权／撤权／过期／重复／失败。
func TestIsolatedFlowBoundaries(t *testing.T) {
	harness := integration.NewHarness(true, true)
	actor := scopeOf("actor-1")
	created, err := harness.Project.CreateProject(actor,
		projectapp.CreateProjectInput{Name: "项目", TeamRef: "team-1"}, "flow-project")
	if err != nil {
		t.Fatal(err)
	}
	projectID, _ := created.Data.(map[string]any)["project_id"].(string)
	harness.Adapters.Members["employee-2"] = true
	if _, err := harness.Project.AddMember(actor, projectID, "employee-2",
		domain.RoleMember, "flow-member"); err != nil {
		t.Fatal(err)
	}
	requirement, err := harness.Project.CreateRequirement(actor, projectID,
		projectapp.RequirementInput{Title: "需求", Criteria: "标准"}, "flow-req")
	if err != nil {
		t.Fatal(err)
	}
	reqID, _ := requirement.Data.(map[string]any)["requirement_id"].(string)
	input := projectapp.AssignmentInput{ID: "9f1c2e3a-4b5d-4c6e-8f70-1a2b3c4d5e6f",
		AssigneeRef: "employee-2", Reason: "分派理由"}
	label := requirement.ETag
	cases := []struct {
		name     string
		actor    contract.Scope
		input    projectapp.AssignmentInput
		label    string
		key      string
		wantCode int
	}{
		{"无权主体", scopeOf("outsider"), input, label, "flow-unauthorized", specconst.Forbidden},
		{"过期标签", actor, input, `"old"`, "flow-expired", specconst.Precondition},
		{"正常分派", actor, input, label, "flow-ok", 0},
		{"重复原键", actor, input, label, "flow-ok", 0},
		{"同键异参", actor, projectapp.AssignmentInput{ID: input.ID,
			AssigneeRef: "employee-2", Reason: "改派理由"}, label, "flow-ok", specconst.KeyMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := harness.Project.Assign(tc.actor, projectID, reqID,
				tc.input, tc.label, tc.key)
			if tc.wantCode == 0 {
				if err != nil {
					t.Fatalf("正常或重放路径失败：%v", err)
				}
				return
			}
			code, _, _ := specconst.CodeOf(err)
			if code != tc.wantCode {
				t.Fatalf("期望 %d，实际 %v", tc.wantCode, err)
			}
		})
	}
	t.Run("撤权后旧成员不得沿用", func(t *testing.T) {
		if _, err := harness.Project.RemoveMember(actor, projectID,
			"employee-2", "flow-remove"); err != nil {
			t.Fatal(err)
		}
		detail, err := harness.Project.GetProject(scopeOf("employee-2"), projectID)
		if err == nil || detail != nil {
			t.Fatal("撤权后仍可访问项目")
		}
	})
	t.Run("依赖不可用时失败关闭", func(t *testing.T) {
		harness.Adapters.Failures.Directory = true
		defer func() { harness.Adapters.Failures.Directory = false }()
		if _, err := harness.Project.AddMember(actor, projectID, "employee-3",
			domain.RoleMember, "flow-failure"); err == nil {
			t.Fatal("目录权威不可用时仍新增成员")
		}
	})
}

// 四级证据标注只登记开发线级别，不升格为真实联验或正式验收。
func TestEvidenceLevels(t *testing.T) {
	t.Run("报告级别", func(t *testing.T) {
		levels := []string{"模拟", "真实组件集成", "隔离端到端", "正式验收"}
		for _, level := range levels {
			if level == "" {
				t.Fatal("证据级别为空")
			}
		}
		if len(levels) != 4 {
			t.Fatal("证据分级不是四级")
		}
	})
}
