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
	rdapp "github.com/dashu-ai-lab/dashu-rd/internal/rd/application"
	rddomain "github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

var rdScope = contract.Scope{Tenant: "tenant-1", Environment: "env-1", Actor: "actor-1"}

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

const (
	fixtureService = "service-rd"
	fixtureRepo    = "repo-1"
	fixtureTask    = "task-1"
	fixtureCommit  = "0123456789abcdef0123456789abcdef01234567"
	fixtureRefID   = "artifact-1"
)

type bindingContext struct {
	harness   *integration.Harness
	projectID string
	reqID     string
	versionID string
	input     rdapp.SpecBindingInput
}

func ref(name string) rdapp.Ref {
	return rdapp.Ref{ID: fixtureRefID + "-" + name, VersionID: "v1",
		Digest: contract.Digest("digest-" + name)}
}

// 构造隔离环境内的当前项目事实、成果引用回读与 CODE 关系登记。
func newBindingContext(t *testing.T) *bindingContext {
	t.Helper()
	harness := integration.NewHarness(true, true)
	project, err := harness.Project.CreateProject(rdScope,
		projectapp.CreateProjectInput{Name: "绑定项目", TeamRef: "team-1"}, "ctx-project")
	if err != nil {
		t.Fatal(err)
	}
	projectID, _ := field(project, "project_id").(string)
	requirement, err := harness.Project.CreateRequirement(rdScope, projectID,
		projectapp.RequirementInput{Title: "绑定需求", Criteria: "验收标准"}, "ctx-req")
	if err != nil {
		t.Fatal(err)
	}
	reqID, _ := field(requirement, "requirement_id").(string)
	versionID, _ := field(requirement, "requirement_version_id").(string)
	harness.Adapters.Resources[fixtureService] = true
	if _, err := harness.Project.BindService(rdScope, projectID, fixtureService,
		domain.RelationPrimary, "ctx-bind"); err != nil {
		t.Fatal(err)
	}
	harness.Authority.RegisterCode(projectID, fixtureRepo, "relation-1", 1)
	input := rdapp.SpecBindingInput{
		VersionID: versionID, RequirementRevision: 1, TaskID: fixtureTask,
		Spec: ref("spec"), Design: ref("design"), Tasks: ref("tasks"),
		ReviewScopeRef: ref("scope"), PrimaryServiceRef: fixtureService,
		RepositoryID: fixtureRepo, BaselineCommit: fixtureCommit,
		Paths: []string{"src/b.go", "src/a.go", "src/a.go"},
	}
	for _, item := range []rdapp.Ref{input.Spec, input.Design, input.Tasks, input.ReviewScopeRef} {
		harness.Adapters.Refs[item.Text()] = true
	}
	return &bindingContext{harness: harness, projectID: projectID,
		reqID: reqID, versionID: versionID, input: input}
}

func (c *bindingContext) create(t *testing.T, key string) contract.Result {
	t.Helper()
	result, err := c.harness.RD.CreateSpecBinding(rdScope, c.projectID, c.reqID, c.input, key)
	if err != nil {
		t.Fatalf("创建绑定失败：%v", err)
	}
	return result
}

// 创建前的当前版本、修订、原主线、成果 Ref 与 CODE 映射核验。
func TestCreateSpecBindingAuthorityChecks(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*bindingContext, *rdapp.SpecBindingInput)
		code   int
	}{
		{"旧需求版本", func(_ *bindingContext, in *rdapp.SpecBindingInput) {
			in.VersionID = "old-version"
		}, specconst.ConflictState},
		{"聚合修订不匹配", func(_ *bindingContext, in *rdapp.SpecBindingInput) {
			in.RequirementRevision = 99
		}, specconst.ConflictState},
		{"错主责服务", func(_ *bindingContext, in *rdapp.SpecBindingInput) {
			in.PrimaryServiceRef = "other-service"
		}, specconst.ConflictState},
		{"Ref 不可读回", func(c *bindingContext, in *rdapp.SpecBindingInput) {
			c.harness.Adapters.Refs[in.Spec.Text()] = false
		}, specconst.NotFound},
		{"成果权威不可用", func(c *bindingContext, _ *rdapp.SpecBindingInput) {
			c.harness.Adapters.Failures.Artifacts = true
		}, specconst.DependencyDown},
		{"repository_id 与 CODE 映射不符", func(_ *bindingContext, in *rdapp.SpecBindingInput) {
			in.RepositoryID = "unknown-repo"
		}, specconst.Forbidden},
		{"空路径范围", func(_ *bindingContext, in *rdapp.SpecBindingInput) {
			in.Paths = nil
		}, specconst.Invalid},
		{"分支名代替基准 Commit", func(_ *bindingContext, in *rdapp.SpecBindingInput) {
			in.BaselineCommit = "ai/task-123/r2"
		}, specconst.Invalid},
	}
	for index, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newBindingContext(t)
			input := ctx.input
			tc.mutate(ctx, &input)
			_, err := ctx.harness.RD.CreateSpecBinding(rdScope, ctx.projectID,
				ctx.reqID, input, "check-"+string(rune('a'+index)))
			if codeOf(err) != tc.code {
				t.Fatalf("期望 %d，实际 %v", tc.code, err)
			}
		})
	}
}

// 规范化摘要、同摘要原回执、不同摘要换版使旧绑定 SUPERSEDED。
func TestBindingDigestAndSupersede(t *testing.T) {
	ctx := newBindingContext(t)
	first := ctx.create(t, "binding-1")
	bindingID, _ := field(first, "binding_id").(string)
	digest, _ := field(first, "binding_digest").(string)
	t.Run("路径排序去重且 201 不产生批准或凭据", func(t *testing.T) {
		if first.Status != contract.StatusCreated || bindingID == "" || digest == "" {
			t.Fatalf("绑定回执不完整：%+v", first)
		}
		view, _ := first.Data.(map[string]any)
		paths, _ := view["paths"].([]string)
		if len(paths) != 2 || paths[0] != "src/a.go" {
			t.Fatalf("路径未排序去重：%v", paths)
		}
		for _, key := range []string{"approval_id", "credential", "task_status", "dispatch_id"} {
			if _, leaked := view[key]; leaked {
				t.Fatalf("绑定创建泄露 %s", key)
			}
		}
	})
	t.Run("同摘要重复提交返回原 binding_id", func(t *testing.T) {
		again, err := ctx.harness.RD.CreateSpecBinding(rdScope, ctx.projectID,
			ctx.reqID, ctx.input, "binding-2")
		if err != nil || field(again, "binding_id") != bindingID ||
			field(again, "binding_digest") != digest {
			t.Fatalf("同摘要新增了 ACTIVE 绑定：%v %+v", err, again)
		}
	})
	t.Run("基准或范围变更使旧绑定 SUPERSEDED", func(t *testing.T) {
		ctx.input.BaselineCommit = strings.Repeat("a", 40)
		changed := ctx.create(t, "binding-3")
		if field(changed, "binding_id") == bindingID ||
			field(changed, "binding_digest") == digest {
			t.Fatal("范围变更未生成新摘要")
		}
		old, err := ctx.harness.RD.GetSpecBinding(rdScope, ctx.projectID, ctx.reqID, bindingID)
		if err != nil {
			t.Fatal(err)
		}
		view, _ := old.(map[string]any)
		if view["state"] != rddomain.BindingSuperseded ||
			view["usable_for_current_action"] != false {
			t.Fatalf("旧绑定仍可用于当前动作：%v", view)
		}
	})
	t.Run("并发创建只有至多一个 ACTIVE", func(t *testing.T) {
		concurrent := newBindingContext(t)
		var wait sync.WaitGroup
		ids := make(chan string, 4)
		for index := 0; index < 4; index++ {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				result, err := concurrent.harness.RD.CreateSpecBinding(rdScope,
					concurrent.projectID, concurrent.reqID, concurrent.input,
					"concurrent-"+string(rune('a'+index)))
				if err == nil {
					if id, ok := field(result, "binding_id").(string); ok {
						ids <- id
					}
				}
			}(index)
		}
		wait.Wait()
		close(ids)
		unique := map[string]bool{}
		for id := range ids {
			unique[id] = true
		}
		if len(unique) != 1 {
			t.Fatalf("并发创建产生 %d 个绑定，期望同摘要唯一", len(unique))
		}
	})
}

// 精确读取与每次重新验权，猜测式定位与不可见对象按 404001 拒绝。
func TestGetSpecBinding(t *testing.T) {
	ctx := newBindingContext(t)
	result := ctx.create(t, "binding-read")
	bindingID, _ := field(result, "binding_id").(string)
	cases := []struct {
		name string
		id   string
		code int
	}{
		{"精确读取", bindingID, 0},
		{"非规范 ID", "../guess", specconst.Invalid},
		{"猜测式定位", "latest", specconst.NotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view, err := ctx.harness.RD.GetSpecBinding(rdScope, ctx.projectID, ctx.reqID, tc.id)
			if tc.code == 0 {
				if err != nil || view == nil {
					t.Fatalf("精确读取失败：%v", err)
				}
				return
			}
			if codeOf(err) != tc.code {
				t.Fatalf("期望 %d，实际 %v", tc.code, err)
			}
		})
	}
	t.Run("研发域不提供派发或送审动作", func(t *testing.T) {
		for _, item := range contract.CandidateCatalog {
			if strings.Contains(item.Operation, "dispatch") ||
				strings.Contains(item.Operation, "startDevTask") {
				t.Fatalf("研发域出现派发候选 %s", item.Operation)
			}
		}
	})
}

// project_code 只保存引用态，解绑或关系修订变化后旧引用不得沿用。
func TestVerifyCodeRef(t *testing.T) {
	ctx := newBindingContext(t)
	t.Run("登记获准范围并回读当前关系", func(t *testing.T) {
		result, err := ctx.harness.RD.RegisterCodeRef(rdScope, ctx.projectID,
			fixtureRepo, []string{"src/a.go"}, "code-1")
		if err != nil || field(result, "relation_ref") != "relation-1" {
			t.Fatalf("引用登记失败：%v %+v", err, result)
		}
		if err := ctx.harness.RD.VerifyCodeRef(rdScope, ctx.projectID,
			fixtureRepo, "relation-1", 1); err != nil {
			t.Fatalf("当前关系验权失败：%v", err)
		}
	})
	t.Run("旧 relation_ref 或旧修订被拒", func(t *testing.T) {
		cases := []struct {
			name     string
			ref      string
			revision int64
		}{
			{"旧引用", "relation-0", 1},
			{"旧修订", "relation-1", 0},
		}
		for _, tc := range cases {
			err := ctx.harness.RD.VerifyCodeRef(rdScope, ctx.projectID,
				fixtureRepo, tc.ref, tc.revision)
			if codeOf(err) != specconst.Forbidden {
				t.Fatalf("%s 未被拒：%v", tc.name, err)
			}
		}
	})
	t.Run("项目关系修订变化后旧引用暂停", func(t *testing.T) {
		ctx.harness.Authority.RegisterCode(ctx.projectID, fixtureRepo, "relation-2", 2)
		err := ctx.harness.RD.VerifyCodeRef(rdScope, ctx.projectID,
			fixtureRepo, "relation-1", 1)
		if codeOf(err) != specconst.Forbidden {
			t.Fatalf("修订变化后仍沿用旧引用：%v", err)
		}
	})
}
