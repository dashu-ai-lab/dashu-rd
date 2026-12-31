// Package transport 是单宿主统一私有 HTTP 监听的协议层。
// 只做身份、目录、严格解码、信封与错误映射，不写任何业务表。
package transport

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
	projectapp "github.com/dashu-ai-lab/dashu-rd/internal/project/application"
	rdapp "github.com/dashu-ai-lab/dashu-rd/internal/rd/application"
)

// Ports 由组合根注入：两域应用端口与各自独立启用门禁。
type Ports struct {
	Project        *projectapp.Service
	RD             *rdapp.Service
	ProjectEnabled bool
	RDEnabled      bool
	PublicBase     string
}

type handlerFunc func(*http.Request, contract.Identity, map[string]string) (contract.Result, error)

// Handler 按方法与路径绑定唯一业务域，不靠 URL 前缀推断领域权限。
type Handler struct {
	ports  Ports
	routes map[string]handlerFunc
}

// NewHandler 建立 12 项宿主目录的窄端口装配点；候选与目录缺项不注册。
func NewHandler(ports Ports) *Handler {
	h := &Handler{ports: ports}
	h.routes = map[string]handlerFunc{
		"createProject":            h.createProject,
		"bindProjectService":       h.bindProjectService,
		"getProjectServiceBinding": h.getProjectServiceBinding,
		"listProjects":             h.listProjects,
		"getProject":               h.getProject,
		"listProjectServices":      h.listProjectServices,
		"recordDecision":           h.recordDecision,
		"getDecision":              h.getDecision,
		"createSpecBinding":        h.createSpecBinding,
		"getSpecBinding":           h.getSpecBinding,
		"recordTraceRelation":      h.recordTraceRelation,
		"getTraceability":          h.getTraceability,
	}
	return h
}

// ServeHTTP 依次处理路径策略、目录、可信身份、域门禁与业务用例。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	requestID := contract.NewRequestID()
	if !validPath(r) {
		contract.WriteError(w, requestID, specconst.New(specconst.NotFound))
		return
	}
	route, params, found := contract.FindRoute(r.Method, r.URL.Path)
	if !found {
		if allowed := contract.RoutesForMethod(r.URL.Path); len(allowed) > 0 {
			contract.WriteMethodNotAllowed(w, requestID, allowed)
			return
		}
		for _, candidate := range contract.HostRoutes {
			if _, ok := contract.MatchPath(candidate.Path, r.URL.Path); ok {
				contract.WriteMethodNotAllowed(w, requestID, contract.RoutesForMethod(candidate.Path))
				return
			}
		}
		contract.WriteError(w, requestID, specconst.New(specconst.NotFound))
		return
	}
	identity, err := contract.Authenticate(r, route.Operation)
	if err != nil {
		contract.WriteError(w, requestID, err)
		return
	}
	requestID = identity.RequestID
	if err := h.gate(route); err != nil {
		contract.WriteError(w, requestID, err)
		return
	}
	if route.Domain == specconst.RDCollabDomain && !validID(identity.ProjectID) {
		contract.WriteError(w, requestID, specconst.New(specconst.Forbidden))
		return
	}
	fn, ok := h.routes[route.Operation]
	if !ok {
		contract.WriteError(w, requestID, specconst.New(specconst.NotFound))
		return
	}
	result, err := fn(r, identity, params)
	if err != nil {
		contract.WriteError(w, requestID, err)
		return
	}
	contract.WriteSuccess(w, requestID, result)
}

// validPath 拒绝尾斜杠、大小写变体、重复编码与转义路径不一致。
func validPath(r *http.Request) bool {
	path := r.URL.Path
	if path == "" || !strings.HasPrefix(path, specconst.PrivatePrefix) {
		return false
	}
	if strings.HasSuffix(path, "/") || strings.Contains(path, "//") {
		return false
	}
	if r.URL.EscapedPath() != path || strings.ToLower(path) != path {
		return false
	}
	return true
}

func validID(value string) bool { return contract.ValidateID(value) == nil }

// gate 区分外围子系统未启用与已启用但依赖不可用；研发启用以项目启用为前置。
func (h *Handler) gate(route contract.Route) error {
	if route.Domain == specconst.ProjectDomain {
		if !h.ports.ProjectEnabled {
			return specconst.New(specconst.DependencyDown)
		}
		return nil
	}
	if !h.ports.ProjectEnabled {
		return specconst.New(specconst.DependencyDown)
	}
	if !h.ports.RDEnabled {
		return specconst.New(specconst.PolicyDown)
	}
	return nil
}

func (h *Handler) createProject(r *http.Request, identity contract.Identity,
	_ map[string]string) (contract.Result, error) {
	var input projectapp.CreateProjectInput
	if err := contract.StrictDecode(r.Body, &input); err != nil {
		return contract.Result{}, err
	}
	key, err := contract.RequireKey(r)
	if err != nil {
		return contract.Result{}, err
	}
	return h.ports.Project.CreateProject(identity.Scope, input, key)
}

type bindingInput struct {
	ServiceRef string `json:"service_ref"`
	Relation   string `json:"relation"`
	Reason     string `json:"reason,omitempty"`
}

func (h *Handler) bindProjectService(r *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	var input bindingInput
	if err := contract.StrictDecode(r.Body, &input); err != nil {
		return contract.Result{}, err
	}
	key, err := contract.RequireKey(r)
	if err != nil {
		return contract.Result{}, err
	}
	return h.ports.Project.BindService(identity.Scope, params["project_id"],
		input.ServiceRef, input.Relation, key)
}

func (h *Handler) getProjectServiceBinding(_ *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	data, err := h.ports.Project.GetServiceBinding(identity.Scope, params["project_id"], params["binding_id"])
	return contract.Result{Status: http.StatusOK, Data: data}, err
}

func (h *Handler) listProjects(r *http.Request, identity contract.Identity,
	_ map[string]string) (contract.Result, error) {
	limit, err := queryLimit(r)
	if err != nil {
		return contract.Result{}, err
	}
	data, err := h.ports.Project.ListProjects(identity.Scope, limit)
	if err != nil {
		return contract.Result{}, err
	}
	return contract.PublicProjection("listProjects", data)
}

func (h *Handler) getProject(_ *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	data, err := h.ports.Project.GetProject(identity.Scope, params["project_id"])
	return contract.Result{Status: http.StatusOK, Data: data}, err
}

func (h *Handler) listProjectServices(_ *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	data, err := h.ports.Project.ListProjectServices(identity.Scope, params["project_id"])
	if err != nil {
		return contract.Result{}, err
	}
	return contract.PublicProjection("listProjectServices", data)
}

func (h *Handler) recordDecision(r *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	var input projectapp.DecisionInput
	if err := contract.StrictDecode(r.Body, &input); err != nil {
		return contract.Result{}, err
	}
	key, err := contract.RequireKey(r)
	if err != nil {
		return contract.Result{}, err
	}
	return h.ports.Project.RecordDecision(identity.Scope, params["project_id"], input, key)
}

func (h *Handler) getDecision(_ *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	data, err := h.ports.Project.GetDecision(identity.Scope, params["project_id"], params["decision_id"])
	return contract.Result{Status: http.StatusOK, Data: data}, err
}

func (h *Handler) createSpecBinding(r *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	var input rdapp.SpecBindingInput
	if err := contract.StrictDecode(r.Body, &input); err != nil {
		return contract.Result{}, err
	}
	key, err := contract.RequireKey(r)
	if err != nil {
		return contract.Result{}, err
	}
	return h.ports.RD.CreateSpecBinding(identity.Scope, identity.ProjectID,
		params["requirement_id"], input, key)
}

func (h *Handler) getSpecBinding(_ *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	data, err := h.ports.RD.GetSpecBinding(identity.Scope, identity.ProjectID,
		params["requirement_id"], params["binding_id"])
	return contract.Result{Status: http.StatusOK, Data: data}, err
}

func (h *Handler) recordTraceRelation(r *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	var input rdapp.TraceInput
	if err := contract.StrictDecode(r.Body, &input); err != nil {
		return contract.Result{}, err
	}
	return h.ports.RD.RecordTraceRelation(identity.Scope, identity.ProjectID,
		params["requirement_id"], input)
}

func (h *Handler) getTraceability(r *http.Request, identity contract.Identity,
	params map[string]string) (contract.Result, error) {
	query := rdapp.TraceabilityQuery{Separable: r.URL.Query().Get("separable") != "false"}
	public := r.URL.Query().Get("projection") == "public"
	if !public {
		query.VersionID = r.URL.Query().Get("requirement_version_id")
		query.BindingID = r.URL.Query().Get("binding_id")
		if raw := r.URL.Query().Get("delivery_round"); raw != "" {
			round, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || round < 1 {
				return contract.Result{}, specconst.New(specconst.Invalid)
			}
			query.DeliveryRound = round
		}
	}
	data, err := h.ports.RD.Traceability(identity.Scope, identity.ProjectID,
		params["requirement_id"], query)
	if err != nil {
		return contract.Result{}, err
	}
	if public {
		return contract.PublicProjection("getTraceability", data)
	}
	return contract.Result{Status: http.StatusOK, Data: data}, nil
}

// queryLimit 解析分页上限，缺省 50、越界按 400003 拒绝。
func queryLimit(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return contract.ValidateLimit(0)
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, specconst.New(specconst.Invalid)
	}
	return contract.ValidateLimit(value)
}
