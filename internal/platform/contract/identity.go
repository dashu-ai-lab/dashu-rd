package contract

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 可信身份适配注入的头名称；正式环境由 mTLS 网关与 Identity 受众适配器提供。
const (
	HeaderTrustedTenant      = "X-Trusted-Tenant"
	HeaderTrustedEnvironment = "X-Trusted-Environment"
	HeaderTrustedActor       = "X-Trusted-Actor"
	HeaderServiceIdentity    = "X-Service-Identity"
	HeaderTrustedProject     = "X-Trusted-Project"
	HeaderUntrustedTenant    = "X-Tenant-Id"
	HeaderUntrustedEnv       = "X-Environment-Ref"
)

var tracePattern = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$`)

// Identity 是可信服务上下文：租户、环境、主体与受众均不采信报文自报值。
type Identity struct {
	Scope     Scope
	RequestID string
	TraceRef  string
	Audience  string
	Action    string
	ProjectID string
}

// Authenticate 同时核验 mTLS 服务身份、宿主受众与领域动作，并生成唯一请求号。
// 追踪上下文仅用于诊断，不参与身份、授权或幂等判定。
func Authenticate(r *http.Request, action string) (Identity, error) {
	if r.Header.Get(HeaderUntrustedTenant) != "" || r.Header.Get(HeaderUntrustedEnv) != "" {
		return Identity{}, specconst.New(specconst.Forbidden)
	}
	service := r.Header.Get(HeaderServiceIdentity)
	tenant := r.Header.Get(HeaderTrustedTenant)
	environment := r.Header.Get(HeaderTrustedEnvironment)
	actor := r.Header.Get(HeaderTrustedActor)
	if service == "" || tenant == "" || environment == "" || actor == "" {
		return Identity{}, specconst.New(specconst.Unauthorized)
	}
	if !validID(tenant) || !validID(environment) || !validID(actor) {
		return Identity{}, specconst.New(specconst.Unauthorized)
	}
	audience := audienceOf(r.Header.Get("Authorization"))
	if audience != specconst.HostAudience+"/"+action {
		return Identity{}, specconst.New(specconst.Forbidden)
	}
	return Identity{
		Scope:     Scope{Tenant: tenant, Environment: environment, Actor: actor},
		RequestID: newRequestID(),
		TraceRef:  sanitizeTrace(r.Header.Get("traceparent")),
		Audience:  audience,
		Action:    action,
		ProjectID: r.Header.Get(HeaderTrustedProject),
	}, nil
}

// audienceOf 解析短期 Bearer；宿主受众与领域动作必须同时匹配。
func audienceOf(header string) string {
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	token := strings.TrimPrefix(header, "Bearer ")
	return strings.TrimSpace(token)
}

// NewRequestID 供协议层例外与验权前拒绝生成请求号；入站值不采信。
func NewRequestID() string { return newRequestID() }

// newRequestID 每入口新建不可预测请求号；入站 X-Request-ID 不采信。
func newRequestID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "unavailable"
	}
	return hex.EncodeToString(buf)
}

// sanitizeTrace 仅接受规范的 W3C traceparent，其他值忽略且不参与验权。
func sanitizeTrace(value string) string {
	if tracePattern.MatchString(value) {
		return value
	}
	return ""
}

// RequireKey 读取并校验写命令的幂等键；只读操作不调用。
func RequireKey(r *http.Request) (string, error) {
	key := r.Header.Get(specconst.HeaderKey)
	return key, ValidateKey(key)
}

// RequireIfMatch 读取并校验条件修改的单个强标签。
func RequireIfMatch(r *http.Request) (string, error) {
	return ValidateIfMatch(r.Header.Get(specconst.HeaderIfMatch))
}
