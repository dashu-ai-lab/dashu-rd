// Package contract 提供宿主路由目录、信封、可信身份、严格解码与持久命令公共线规。
// 只实现公共约定与目录，不承载任何业务域的写入事实。
package contract

import (
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 契约状态取值；目录状态与「实际路由已上线」严格分离。
const (
	StatusPrivateCandidate = "新私有候选"
	StatusPublicProjection = "公开投影候选"
	StatusDesignBaseline   = "设计基线"
	GatePending            = "GATE_PENDING"
)

// Route 是主分册 §2/§2.2 的逐操作目录项，按方法与路径绑定唯一业务域。
type Route struct {
	Method    string
	Path      string
	Operation string
	Domain    string
	Status    string
	Candidate bool
}

// Candidate 是未联签的目录缺项、跨域交接与延期兼容记录，永不注册路由。
type Candidate struct {
	Operation string
	Kind      string
	Status    string
	Owner     string
	Evidence  string
}

// HostRoutes 是 12 项宿主目录：项目管理域 8 项、研发协作域 4 项。
var HostRoutes = []Route{
	{"POST", "/internal/v1/projects", "createProject", specconst.ProjectDomain, StatusPrivateCandidate, false},
	{"POST", "/internal/v1/projects/{project_id}/service-bindings", "bindProjectService",
		specconst.ProjectDomain, StatusPrivateCandidate, false},
	{"GET", "/internal/v1/projects/{project_id}/service-bindings/{binding_id}", "getProjectServiceBinding",
		specconst.ProjectDomain, StatusPrivateCandidate, false},
	{"GET", "/internal/v1/projects", "listProjects", specconst.ProjectDomain, StatusPublicProjection, false},
	{"GET", "/internal/v1/projects/{project_id}", "getProject", specconst.ProjectDomain,
		StatusPublicProjection, false},
	{"GET", "/internal/v1/projects/{project_id}/services", "listProjectServices",
		specconst.ProjectDomain, StatusPublicProjection, false},
	{"POST", "/internal/v1/projects/{project_id}/decisions", "recordDecision",
		specconst.ProjectDomain, StatusPublicProjection, false},
	{"GET", "/internal/v1/projects/{project_id}/decisions/{decision_id}", "getDecision",
		specconst.ProjectDomain, StatusPublicProjection, false},
	{"POST", "/internal/v1/requirements/{requirement_id}/spec-bindings", "createSpecBinding",
		specconst.RDCollabDomain, StatusPrivateCandidate, false},
	{"GET", "/internal/v1/requirements/{requirement_id}/spec-bindings/{binding_id}", "getSpecBinding",
		specconst.RDCollabDomain, StatusPrivateCandidate, false},
	{"POST", "/internal/v1/requirements/{requirement_id}/trace-relations", "recordTraceRelation",
		specconst.RDCollabDomain, StatusPrivateCandidate, false},
	{"GET", "/internal/v1/requirements/{requirement_id}/traceability", "getTraceability",
		specconst.RDCollabDomain, StatusPrivateCandidate, false},
}

// CandidateCatalog 只登记候选与门禁项，全部默认关闭、不生成生产客户端。
var CandidateCatalog = []Candidate{
	{"submitRequirementAcceptance", "验收提交目录缺项", GatePending, "项目空间、审批", "目录补条目或明确排除的签认"},
	{"getAcceptanceSubmission", "验收提交目录缺项", GatePending, "项目空间、审批", "回执定位字段与 Location 宿主签认"},
	{"getAcceptanceInputs", "验收提交目录缺项", GatePending, "项目空间、审批", "审批只读输入线规签认"},
	{"acceptRdTask", "跨域交接标识映射", GatePending, "任务中心、控制面", "startDevTask 映射与启用条件联签"},
	{"requestPrivateRequirementReview", "跨域交接标识映射", GatePending, "审批、任务中心", "审批查询 Location 所属宿主签认"},
	{"startIndexRun", "集中索引延期兼容记录", GatePending, "控制面、研发协作", "兼容或退出另行评审，首期不启用"},
	{"x-review-status: UNSIGNED", "机器稿待联签", GatePending, "研发协作、控制面", "完整内部 OpenAPI 与双向契约测试"},
	{"RC-J01–RC-J08", "送审口径", GatePending, "联合评审方", "责任域逐项签认，不是结论"},
	{"RC-G1–RC-G5", "实施门禁", GatePending, "联合评审方", "目录、字段、错误、流程、时序五项证据"},
	{"RDDB-Q1–RDDB-G3", "库表待决与门禁", GatePending, "数据库责任域", "归属、结构与同条件复测证据"},
	{"P0-12 / P1-12 / REL-*", "验收门禁", GatePending, "全产品验收责任域", "真实联验与有权发布人放行"},
	{"group-chat / enterprise-integration / external-project", "范围延期", GatePending, "企业集成、项目空间", "独立获准后接入，不作为首验前置"},
}

// Lookup 按方法与路径精确查目录；不靠 URL 前缀或宿主身份推断领域权限。
func Lookup(method, path string) (Route, bool) {
	for _, route := range HostRoutes {
		if route.Method == method && route.Path == path {
			return route, true
		}
	}
	return Route{}, false
}

// RoutesForMethod 返回同一路径已声明的方法，供 405 的 Allow 头使用。
func RoutesForMethod(path string) []string {
	allowed := make([]string, 0, 2)
	for _, route := range HostRoutes {
		if route.Path == path {
			allowed = append(allowed, route.Method)
		}
	}
	return allowed
}

// MatchPath 匹配目录模板并提取路径参数；拒绝大小写、尾斜杠与重复编码变体。
func MatchPath(pattern, path string) (map[string]string, bool) {
	if path != strings.TrimSuffix(path, "/") || pattern == "" {
		return nil, false
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	segments := strings.Split(strings.Trim(pattern, "/"), "/")
	if len(parts) != len(segments) {
		return nil, false
	}
	params := make(map[string]string, 2)
	for index, segment := range segments {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if !validID(parts[index]) || parts[index] == "" {
				return nil, false
			}
			params[strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")] = parts[index]
			continue
		}
		if segment != parts[index] {
			return nil, false
		}
	}
	return params, true
}

// FindRoute 返回命中目录的路由与参数；候选或目录缺项一律不命中。
func FindRoute(method, path string) (Route, map[string]string, bool) {
	for _, route := range HostRoutes {
		params, ok := MatchPath(route.Path, path)
		if ok && route.Method == method && !route.Candidate {
			return route, params, true
		}
	}
	return Route{}, nil, false
}

// CandidateEnabled 恒定返回 false：候选注册尝试被忽略且台账不提级。
func CandidateEnabled(operation string) bool {
	for _, item := range CandidateCatalog {
		if item.Operation == operation {
			return false
		}
	}
	return false
}
