package contract

import (
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 12 项目录按方法与路径绑定唯一业务域，项目空间 8 项、研发协作域 4 项。
func TestHostRoutesCatalog(t *testing.T) {
	t.Run("目录数量与归属分布", func(t *testing.T) {
		if len(HostRoutes) != 12 {
			t.Fatalf("宿主目录应恰为 12 项，实际 %d", len(HostRoutes))
		}
		counts := map[string]int{}
		for _, route := range HostRoutes {
			counts[route.Domain]++
			if route.Candidate {
				t.Fatalf("正式目录出现候选开关：%s", route.Operation)
			}
			if route.Status != StatusPrivateCandidate && route.Status != StatusPublicProjection &&
				route.Status != StatusDesignBaseline {
				t.Fatalf("目录状态未登记：%s", route.Status)
			}
		}
		if counts[specconst.ProjectDomain] != 8 || counts[specconst.RDCollabDomain] != 4 {
			t.Fatalf("归属域分布错误：%v", counts)
		}
	})
	t.Run("同方法路径唯一绑定业务域", func(t *testing.T) {
		seen := map[string]string{}
		for _, route := range HostRoutes {
			key := route.Method + " " + route.Path
			if previous, ok := seen[key]; ok {
				t.Fatalf("%s 同时绑定 %s 与 %s", key, previous, route.Domain)
			}
			seen[key] = route.Domain
			found, ok := Lookup(route.Method, route.Path)
			if !ok || found.Operation != route.Operation {
				t.Fatalf("Lookup 未命中 %s", key)
			}
		}
		if _, ok := Lookup("DELETE", "/internal/v1/projects"); ok {
			t.Fatal("未声明方法被 Lookup 命中")
		}
	})
	t.Run("跨宿主分域路由", func(t *testing.T) {
		project, ok := Lookup("GET", "/internal/v1/projects")
		if !ok || project.Domain != specconst.ProjectDomain {
			t.Fatal("项目列表未由项目管理域装配")
		}
		rd, ok := Lookup("GET", "/internal/v1/requirements/{requirement_id}/traceability")
		if !ok || rd.Domain != specconst.RDCollabDomain {
			t.Fatal("追溯查询未由研发协作域装配")
		}
		if allowed := RoutesForMethod("/internal/v1/projects"); len(allowed) != 2 {
			t.Fatalf("同路径 Allow 方法应恰为 2 项：%v", allowed)
		}
	})
}

// 候选与目录缺项只登记、不注册，状态恒为 GATE_PENDING。
func TestCandidateDefaultClosed(t *testing.T) {
	t.Run("候选台账恒为待决且不命中", func(t *testing.T) {
		if len(CandidateCatalog) == 0 {
			t.Fatal("候选台账为空")
		}
		for _, item := range CandidateCatalog {
			if item.Status != GatePending {
				t.Fatalf("候选 %s 被提级为 %s", item.Operation, item.Status)
			}
			if CandidateEnabled(item.Operation) {
				t.Fatalf("候选 %s 被启用", item.Operation)
			}
			if _, _, ok := FindRoute("POST", "/internal/v1/"+item.Operation); ok {
				t.Fatalf("候选 %s 注册了路由", item.Operation)
			}
		}
		if CandidateEnabled("未登记的候选") {
			t.Fatal("未登记候选被启用")
		}
	})
	t.Run("目录缺项与延期入口逐项登记", func(t *testing.T) {
		want := []string{"submitRequirementAcceptance", "getAcceptanceSubmission", "getAcceptanceInputs",
			"acceptRdTask", "requestPrivateRequirementReview", "startIndexRun",
			"x-review-status: UNSIGNED", "RC-G1–RC-G5", "RDDB-Q1–RDDB-G3",
			"P0-12 / P1-12 / REL-*", "group-chat / enterprise-integration / external-project"}
		for _, operation := range want {
			found := false
			for _, item := range CandidateCatalog {
				if item.Operation == operation {
					found = true
				}
			}
			if !found {
				t.Fatalf("台账缺少候选 %s", operation)
			}
		}
	})
}

// 路径策略拒绝尾斜杠、大小写、重复编码与非规范 id，且不产生路径参数。
func TestMatchPathPolicy(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		path    string
		want    bool
	}{
		{"精确命中", "/internal/v1/projects/{project_id}", "/internal/v1/projects/p-1", true},
		{"尾斜杠", "/internal/v1/projects", "/internal/v1/projects/", false},
		{"大小写变体", "/internal/v1/projects", "/internal/v1/Projects", false},
		{"重复编码", "/internal/v1/projects/p-1", "/internal/v1/projects/%70-1", false},
		{"路径段长度不符", "/internal/v1/projects/{project_id}", "/internal/v1/projects", false},
		{"非法 id", "/internal/v1/projects/{project_id}", "/internal/v1/projects/a/b", false},
		{"空模式", "", "/internal/v1/projects", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params, ok := MatchPath(tc.pattern, tc.path)
			if ok != tc.want {
				t.Fatalf("MatchPath(%s) = %v，期望 %v", tc.path, ok, tc.want)
			}
			if tc.want && strings.HasSuffix(tc.pattern, "}") && params["project_id"] == "" {
				t.Fatal("未提取路径参数")
			}
		})
	}
	t.Run("FindRoute 只命中非候选", func(t *testing.T) {
		route, params, ok := FindRoute("GET", "/internal/v1/projects/p-1")
		if !ok || route.Operation != "getProject" || params["project_id"] != "p-1" {
			t.Fatalf("目录查找失败：%v %v", route, params)
		}
		if _, _, ok := FindRoute("PUT", "/internal/v1/projects/p-1"); ok {
			t.Fatal("未声明方法命中 FindRoute")
		}
	})
}
