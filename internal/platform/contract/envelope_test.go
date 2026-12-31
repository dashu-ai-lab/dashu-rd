package contract

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) Envelope {
	t.Helper()
	var envelope Envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("信封不是 JSON：%v", err)
	}
	return envelope
}

// 三字段信封、错误码与状态等式、405 协议层例外与公开固定 Schema。
func TestEnvelopeAndErrors(t *testing.T) {
	t.Run("成功信封恰为三字段", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		WriteSuccess(recorder, "req-1", Result{Status: StatusOK,
			Data: map[string]any{"items": []any{}, "next_cursor": nil}})
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil || len(raw) != 3 {
			t.Fatalf("信封字段数不恰为 3：%v %v", err, raw)
		}
		envelope := decodeEnvelope(t, recorder)
		if envelope.Code != specconst.SuccessCode || envelope.Message != specconst.SuccessMessage {
			t.Fatalf("成功码或文案错误：%+v", envelope)
		}
		if recorder.Header().Get(specconst.HeaderRequestID) != "req-1" ||
			recorder.Header().Get(specconst.HeaderCache) != specconst.CacheNoStore {
			t.Fatal("缺少请求号或 no-store")
		}
	})
	t.Run("授权依赖不可用按 503002 失败关闭", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		WriteError(recorder, "req-2", specconst.New(specconst.PolicyDown))
		envelope := decodeEnvelope(t, recorder)
		if envelope.Code != specconst.PolicyDown || recorder.Code != specconst.HTTPServiceUnavailable {
			t.Fatalf("错误码或状态错误：%+v status=%d", envelope, recorder.Code)
		}
		if envelope.Message == "" || envelope.Data != nil {
			t.Fatal("异常缺可展示描述或 data 非 null")
		}
		if envelope.Code/specconst.StatusDivisor != recorder.Code {
			t.Fatal("同步错误不满足状态等式")
		}
	})
	t.Run("401 带 WWW-Authenticate", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		WriteError(recorder, "req-3", specconst.New(specconst.Unauthorized))
		if recorder.Header().Get(specconst.HeaderChallenge) != specconst.BearerChallenge {
			t.Fatal("Bearer 401 缺挑战头")
		}
	})
	t.Run("405 无正文且带 Allow 与公共头", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		WriteMethodNotAllowed(recorder, "req-4", []string{"GET", "POST"})
		if recorder.Code != http.StatusMethodNotAllowed || recorder.Body.Len() != 0 {
			t.Fatalf("405 例外带正文或状态错误：%d %q", recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get(specconst.HeaderAllow) != "GET, POST" ||
			recorder.Header().Get(specconst.HeaderRequestID) != "req-4" ||
			recorder.Header().Get(specconst.HeaderCache) != specconst.CacheNoStore {
			t.Fatal("405 缺 Allow／请求号／no-store")
		}
	})
}

// 公开 V1.0.10 固定五字段投影，不制造 Ref 或空证据。
func TestPublicProjection(t *testing.T) {
	view := map[string]any{"requirement_id": "r-1", "requirement_version_id": "r-1-v1",
		"spec": nil, "evidence": []any{}, "completeness": "NOT_READY",
		"binding_id": "私有字段", "task_ids": []string{"t-1"}}
	cases := []struct {
		name string
		kind string
		data any
		code int
	}{
		{"公开追溯固定五字段", "getTraceability", view, 0},
		{"无规格返回状态冲突", "getTraceability", map[string]any{"requirement_version_id": nil},
			specconst.ConflictState},
		{"非对象返回状态冲突", "getTraceability", []string{"x"}, specconst.ConflictState},
		{"公开数组超限", "getTraceability", map[string]any{"requirement_version_id": "v1",
			"evidence": make([]any, MaxLimit+1)}, specconst.ConflictState},
		{"其他公开入口缺数据", "listProjects", nil, specconst.DependencyDown},
		{"其他公开入口正常", "listProjects", map[string]any{"items": []any{}, "next_cursor": nil}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := PublicProjection(tc.kind, tc.data)
			if tc.code != 0 {
				if codeOf(err) != tc.code {
					t.Fatalf("期望码 %d，实际 %v", tc.code, err)
				}
				return
			}
			if err != nil || result.Status != StatusOK {
				t.Fatalf("投影失败：%v", err)
			}
			projection, ok := result.Data.(map[string]any)
			if !ok {
				t.Fatal("投影结果不是对象")
			}
			if _, leaked := projection["binding_id"]; leaked {
				t.Fatal("私有扩展字段进入公开投影")
			}
			if tc.kind != "getTraceability" {
				return
			}
			if len(projection) != 5 {
				t.Fatalf("公开字段数不恰为 5：%v", projection)
			}
			for _, field := range []string{"requirement_id", "requirement_version_id",
				"spec", "evidence", "completeness"} {
				if _, ok := projection[field]; !ok {
					t.Fatalf("固定字段 %s 缺失", field)
				}
			}
		})
	}
}
