package contract

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 成功状态码具名常量；失败状态一律由 specconst.StatusOf 从登记码映射。
const (
	StatusOK       = 200
	StatusCreated  = 201
	StatusAccepted = 202
)

// Envelope 是顶层恰为 code／message／data 的三字段信封。
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// Result 是应用用例的成功回执，携带状态码、正文与可选 Location／ETag。
type Result struct {
	Status   int
	Data     any
	Location string
	ETag     string
}

// writeHeaders 统一返回请求号与 no-store；Location／ETag 只在成功回执出现。
func writeHeaders(w http.ResponseWriter, requestID string, result Result) {
	w.Header().Set(specconst.HeaderRequestID, requestID)
	w.Header().Set(specconst.HeaderCache, specconst.CacheNoStore)
	if result.Location != "" {
		w.Header().Set(specconst.HeaderLocation, result.Location)
	}
	if result.ETag != "" {
		w.Header().Set(specconst.HeaderETag, result.ETag)
	}
}

// WriteSuccess 输出成功信封；状态码由用例给出，不把 202 当执行成功。
func WriteSuccess(w http.ResponseWriter, requestID string, result Result) {
	writeHeaders(w, requestID, result)
	w.Header().Set("Content-Type", specconst.JSONMediaType)
	w.WriteHeader(result.Status)
	_ = json.NewEncoder(w).Encode(Envelope{Code: specconst.SuccessCode, Message: specconst.SuccessMessage,
		Data: result.Data})
}

// WriteError 按层间带码错误输出错误码与可安全展示描述，不猜码、不透传原因链。
func WriteError(w http.ResponseWriter, requestID string, err error) {
	code, message, _ := specconst.CodeOf(err)
	status := specconst.StatusOf(code)
	w.Header().Set(specconst.HeaderRequestID, requestID)
	w.Header().Set(specconst.HeaderCache, specconst.CacheNoStore)
	if status == http.StatusUnauthorized {
		w.Header().Set(specconst.HeaderChallenge, specconst.BearerChallenge)
	}
	w.Header().Set("Content-Type", specconst.JSONMediaType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{Code: code, Message: message, Data: nil})
}

// WriteMethodNotAllowed 是 405 协议层例外：无正文、带 Allow 与公共头。
func WriteMethodNotAllowed(w http.ResponseWriter, requestID string, allowed []string) {
	w.Header().Set(specconst.HeaderRequestID, requestID)
	w.Header().Set(specconst.HeaderCache, specconst.CacheNoStore)
	w.Header().Set(specconst.HeaderAllow, strings.Join(allowed, ", "))
	w.WriteHeader(http.StatusMethodNotAllowed)
}

// PublicProjection 按控制面公开 V1.0.10 固定字段投影，不新增字段或枚举。
// 无规格、不可安全分割或权威未知时返回对应错误，不制造 Ref 或空证据。
func PublicProjection(kind string, data any) (Result, error) {
	if kind != "getTraceability" {
		if data == nil {
			return Result{}, specconst.New(specconst.DependencyDown)
		}
		return Result{Status: http.StatusOK, Data: data}, nil
	}
	view, ok := data.(map[string]any)
	if !ok || view["requirement_version_id"] == nil {
		return Result{}, specconst.New(specconst.ConflictState)
	}
	projection := make(map[string]any, 5)
	for _, field := range []string{"requirement_id", "requirement_version_id", "spec", "evidence", "completeness"} {
		projection[field] = view[field]
	}
	if evidence, ok := projection["evidence"].([]any); ok && len(evidence) > MaxLimit {
		return Result{}, specconst.New(specconst.ConflictState)
	}
	return Result{Status: http.StatusOK, Data: projection}, nil
}
