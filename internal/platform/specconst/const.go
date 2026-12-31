// Package specconst 集中声明已登记六位错误码、可安全展示描述与公共协议常量。
// 各层返回的 error 必须自带登记码与描述，传输层只取码映射、不猜码、不另造错误框架。
package specconst

import (
	"errors"
	"fmt"
)

// 已登记六位码；同步错误满足 floor(code/1000) 等于实际 HTTP 状态码。
const (
	InvalidFormat   = 400001
	Missing         = 400002
	Invalid         = 400003
	Unauthorized    = 401001
	Expired         = 401002
	Forbidden       = 403001
	NotFound        = 404001
	ConflictState   = 409001
	KeyMismatch     = 409002
	RateLimited     = 429001
	QuotaExhausted  = 429002
	Internal        = 500001
	DatabaseDown    = 503001
	PolicyDown      = 503002
	DependencyDown  = 503003
	CapacityExhaust = 503004
	UpstreamTimeout = 504001
	Precondition    = 412001
)

// 成功信封、状态等式与协议常量；成功码不是错误码，不参与 405 例外。
const (
	SuccessCode     = 0
	SuccessMessage  = "success"
	StatusDivisor   = 1000
	HeaderRequestID = "X-Request-ID"
	HeaderCache     = "Cache-Control"
	HeaderChallenge = "WWW-Authenticate"
	HeaderAllow     = "Allow"
	HeaderLocation  = "Location"
	HeaderIfMatch   = "If-Match"
	HeaderETag      = "ETag"
	HeaderKey       = "Idempotency-Key"
	CacheNoStore    = "no-store"
	JSONMediaType   = "application/json"
	BearerChallenge = "Bearer"
)

// HTTP 状态分档；同步错误由登记码映射，业务代码不散落状态字面值。
const (
	HTTPBadRequest         = 400
	HTTPUnauthorized       = 401
	HTTPForbidden          = 403
	HTTPNotFound           = 404
	HTTPPreconditionFailed = 412
	HTTPConflict           = 409
	HTTPTooManyRequests    = 429
	HTTPInternal           = 500
	HTTPServiceUnavailable = 503
	HTTPGatewayTimeout     = 504
)

// 宿主与两个业务域的稳定标识，按总体方案 §11.1 与技术方案 §2 定名。
const (
	HostAudience   = "dashu-rd"
	ProjectDomain  = "project_management"
	RDCollabDomain = "rd_collaboration"
	PrivatePrefix  = "/internal/v1"
)

// messages 是面向调用方的安全文案，不含栈信息、上游原文或凭据。
var messages = map[int]string{
	InvalidFormat: "请求格式或结构错误", Missing: "缺必填参数或请求头",
	Invalid: "参数值不合法", Unauthorized: "未提供有效凭据", Expired: "凭据已过期",
	Forbidden: "当前主体无操作权限", NotFound: "对象不存在或不可见",
	Precondition: "条件修订不匹配", ConflictState: "对象状态不允许操作",
	KeyMismatch: "同一幂等键对应不同请求", RateLimited: "并发数达到限制",
	QuotaExhausted: "请求频率超限", Internal: "服务内部异常",
	DatabaseDown: "数据库不可用", PolicyDown: "身份或授权依赖不可用",
	DependencyDown: "必需依赖不可用", CapacityExhaust: "服务容量耗尽",
	UpstreamTimeout: "等待上游超时",
}

// registered 登记码到 HTTP 状态的映射，传输层只按此表取状态。
var registered = map[int]int{
	InvalidFormat: HTTPBadRequest, Missing: HTTPBadRequest, Invalid: HTTPBadRequest,
	Precondition: HTTPPreconditionFailed, Unauthorized: HTTPUnauthorized,
	Expired: HTTPUnauthorized, Forbidden: HTTPForbidden, NotFound: HTTPNotFound,
	ConflictState: HTTPConflict, KeyMismatch: HTTPConflict,
	RateLimited: HTTPTooManyRequests, QuotaExhausted: HTTPTooManyRequests,
	Internal: HTTPInternal, DatabaseDown: HTTPServiceUnavailable,
	PolicyDown: HTTPServiceUnavailable, DependencyDown: HTTPServiceUnavailable,
	CapacityExhaust: HTTPServiceUnavailable, UpstreamTimeout: HTTPGatewayTimeout,
}

// Fault 是层间异常：已登记错误码、可安全展示描述与可诊断原因链。
type Fault struct {
	code    int
	message string
	cause   error
}

// Error 只输出码与安全文案，不透传上游原文、凭据或敏感正文。
func (e *Fault) Error() string { return fmt.Sprintf("%d: %s", e.code, e.message) }

// Unwrap 保留原因链，供 errors.Is／errors.As 诊断使用。
func (e *Fault) Unwrap() error { return e.cause }

// Code 返回已登记六位码；未知编号在构造时收敛为内部错误。
func (e *Fault) Code() int { return e.code }

// Message 返回可安全展示的错误描述。
func (e *Fault) Message() string { return e.message }

// Registered 判定编号是否已登记，未知编号一律收敛为内部异常。
func Registered(code int) bool {
	_, ok := messages[code]
	return ok
}

// description 返回登记码的安全文案，未知码收敛为内部异常描述。
func description(code int) (int, string) {
	if text, ok := messages[code]; ok {
		return code, text
	}
	return Internal, messages[Internal]
}

// New 构造已登记码对应的层间异常。
func New(code int) *Fault {
	resolved, text := description(code)
	return &Fault{code: resolved, message: text}
}

// Fail 以登记码与原因构造异常；原因只用于诊断，不进入响应正文。
func Fail(code int, cause error) *Fault {
	fault := New(code)
	fault.cause = cause
	return fault
}

// Wrap 跨层包装时沿用原码，未知或未带码的错误按给定码收敛。
func Wrap(err error, code int) *Fault {
	var coded *Fault
	if errors.As(err, &coded) && coded != nil {
		return &Fault{code: coded.code, message: coded.message, cause: err}
	}
	return Fail(code, err)
}

// CodeOf 提取层间错误的码与安全描述；无码错误返回 ok=false 与收敛值。
func CodeOf(err error) (int, string, bool) {
	var coded *Fault
	if errors.As(err, &coded) && coded != nil {
		return coded.code, coded.message, true
	}
	return Internal, messages[Internal], false
}

// StatusOf 按状态等式把登记码映射到实际 HTTP 状态。
func StatusOf(code int) int {
	if status, ok := registered[code]; ok {
		return status
	}
	return registered[Internal]
}
