package transport_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/integration"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

func trustedHeaders(operation string) map[string]string {
	return map[string]string{
		"X-Service-Identity":      "mtls-service",
		"X-Trusted-Tenant":        "tenant-1",
		"X-Trusted-Environment":   "env-1",
		"X-Trusted-Actor":         "actor-1",
		"X-Trusted-Project":       "p-1",
		"Authorization":           "Bearer " + specconst.HostAudience + "/" + operation,
		specconst.HeaderRequestID: "untrusted",
	}
}

func serve(t *testing.T, handler http.Handler, method, path, body string,
	headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func envelopeCode(t *testing.T, recorder *httptest.ResponseRecorder) int {
	t.Helper()
	var envelope struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    any    `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("响应不是三字段信封：%v %q", err, recorder.Body.String())
	}
	return envelope.Code
}

// 目录、405 例外、路径策略与可信身份／受众四类反例。
func TestHandlerContractAndIdentity(t *testing.T) {
	handler := integration.NewHarness(true, true).Handler
	t.Run("405 无正文且带 Allow 与公共头", func(t *testing.T) {
		recorder := serve(t, handler, "DELETE", "/internal/v1/projects", "", nil)
		if recorder.Code != http.StatusMethodNotAllowed || recorder.Body.Len() != 0 {
			t.Fatalf("405 例外失败：%d %q", recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get(specconst.HeaderAllow) == "" ||
			recorder.Header().Get(specconst.HeaderRequestID) == "" ||
			recorder.Header().Get(specconst.HeaderCache) != specconst.CacheNoStore {
			t.Fatal("405 缺 Allow／请求号／no-store")
		}
	})
	t.Run("路径四变体与未知路径按 404001 拒绝", func(t *testing.T) {
		cases := []struct{ name, path string }{
			{"未知路径", "/internal/v1/unknown"},
			{"尾斜杠", "/internal/v1/projects/"},
			{"大小写变体", "/internal/v1/Projects"},
			{"重复编码", "/internal/v1/projects/%70-1"},
			{"双斜杠", "/internal/v1//projects"},
			{"公开前缀", "/api/v1/projects"},
		}
		for _, tc := range cases {
			recorder := serve(t, handler, "GET", tc.path, "", trustedHeaders("getProject"))
			if recorder.Code != specconst.HTTPNotFound ||
				envelopeCode(t, recorder) != specconst.NotFound {
				t.Fatalf("%s 未按 404001 拒绝：%d %q", tc.name, recorder.Code, recorder.Body.String())
			}
		}
	})
	t.Run("可信身份与受众反例", func(t *testing.T) {
		cases := []struct {
			name    string
			mutate  func(map[string]string)
			code    int
			wantErr int
		}{
			{"缺服务身份", func(h map[string]string) { delete(h, "X-Service-Identity") },
				specconst.HTTPUnauthorized, specconst.Unauthorized},
			{"缺可信租户", func(h map[string]string) { delete(h, "X-Trusted-Tenant") },
				specconst.HTTPUnauthorized, specconst.Unauthorized},
			{"自报租户", func(h map[string]string) { h["X-Tenant-Id"] = "other" },
				specconst.HTTPForbidden, specconst.Forbidden},
			{"自报环境", func(h map[string]string) { h["X-Environment-Ref"] = "other" },
				specconst.HTTPForbidden, specconst.Forbidden},
			{"其他服务受众",
				func(h map[string]string) { h["Authorization"] = "Bearer other-service/listProjects" },
				specconst.HTTPForbidden, specconst.Forbidden},
			{"缺 Bearer", func(h map[string]string) { h["Authorization"] = specconst.HostAudience },
				specconst.HTTPForbidden, specconst.Forbidden},
		}
		for _, tc := range cases {
			headers := trustedHeaders("listProjects")
			tc.mutate(headers)
			recorder := serve(t, handler, "GET", "/internal/v1/projects", "", headers)
			if recorder.Code != tc.code || envelopeCode(t, recorder) != tc.wantErr {
				t.Fatalf("%s 未按码 %d 拒绝：%d %q", tc.name, tc.wantErr,
					recorder.Code, recorder.Body.String())
			}
		}
	})
}

// 请求号、追踪头与真实空结果的公共头语义。
func TestHandlerTraceAndEmptyResult(t *testing.T) {
	handler := integration.NewHarness(true, true).Handler
	t.Run("请求号不采信入站值且追踪头只作诊断", func(t *testing.T) {
		headers := trustedHeaders("listProjects")
		headers["traceparent"] = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01"
		recorder := serve(t, handler, "GET", "/internal/v1/projects", "", headers)
		if recorder.Code != http.StatusOK {
			t.Fatalf("合法请求被拒：%d %q", recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get(specconst.HeaderRequestID) == "untrusted" ||
			recorder.Header().Get(specconst.HeaderRequestID) == "" {
			t.Fatal("采信了入站请求号或未生成新请求号")
		}
		if recorder.Header().Get(specconst.HeaderCache) != specconst.CacheNoStore {
			t.Fatal("缺 no-store")
		}
	})
	t.Run("真实空结果返回成功空 items", func(t *testing.T) {
		recorder := serve(t, handler, "GET", "/internal/v1/projects", "", trustedHeaders("listProjects"))
		var envelope struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		items, ok := envelope.Data["items"].([]any)
		if !ok || len(items) != 0 {
			t.Fatalf("真实空结果未返回空 items：%v", envelope.Data)
		}
		if envelope.Data["next_cursor"] != nil {
			t.Fatal("稳定游标未置 null")
		}
	})
}

// 严格解码、幂等键域、条件写、分页上限与私有扩展不入公开投影。
func TestHandlerLineRules(t *testing.T) {
	handler := integration.NewHarness(true, true).Handler
	cases := []struct {
		name    string
		method  string
		path    string
		body    string
		headers map[string]string
		wantErr int
		status  int
	}{
		{"未知字段", "POST", "/internal/v1/projects", `{"name":"p","team_ref":"t","extra":1}`,
			trustedHeaders("createProject"), specconst.InvalidFormat, specconst.HTTPBadRequest},
		{"重复键", "POST", "/internal/v1/projects", `{"name":"p","name":"q","team_ref":"t"}`,
			trustedHeaders("createProject"), specconst.InvalidFormat, specconst.HTTPBadRequest},
		{"超长报文", "POST", "/internal/v1/projects",
			`{"name":"` + strings.Repeat("x", 64*1024) + `","team_ref":"t"}`,
			trustedHeaders("createProject"), specconst.InvalidFormat, specconst.HTTPBadRequest},
		{"limit 越界", "GET", "/internal/v1/projects?limit=101", "",
			trustedHeaders("listProjects"), specconst.Invalid, specconst.HTTPBadRequest},
		{"limit 非数字", "GET", "/internal/v1/projects?limit=abc", "",
			trustedHeaders("listProjects"), specconst.Invalid, specconst.HTTPBadRequest},
		{"缺幂等键", "POST", "/internal/v1/projects", `{"name":"p","team_ref":"t"}`,
			trustedHeaders("createProject"), specconst.Missing, specconst.HTTPBadRequest},
		{"非 ASCII 幂等键", "POST", "/internal/v1/projects", `{"name":"p","team_ref":"t"}`,
			withHeader(trustedHeaders("createProject"), specconst.HeaderKey, "键"),
			specconst.Invalid, specconst.HTTPBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := serve(t, handler, tc.method, tc.path, tc.body, tc.headers)
			if recorder.Code != tc.status || envelopeCode(t, recorder) != tc.wantErr {
				t.Fatalf("期望 %d/%d，实际 %d %q", tc.status, tc.wantErr,
					recorder.Code, recorder.Body.String())
			}
		})
	}
	t.Run("公开投影不采信私有扩展查询字段", func(t *testing.T) {
		path := "/internal/v1/requirements/r-1/traceability?projection=public" +
			"&requirement_version_id=v1&delivery_round=2&binding_id=b-1"
		recorder := serve(t, handler, "GET", path, "", trustedHeaders("getTraceability"))
		if recorder.Code == http.StatusOK {
			var envelope struct {
				Data map[string]any `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if len(envelope.Data) != 5 {
				t.Fatalf("公开投影字段被私有参数扩展：%v", envelope.Data)
			}
		}
	})
}

func withHeader(headers map[string]string, name, value string) map[string]string {
	clone := map[string]string{}
	for key, val := range headers {
		clone[key] = val
	}
	clone[name] = value
	return clone
}

// 两域独立启用：研发启用以项目启用为前置，停用不返回伪空追溯。
func TestHandlerDomainGates(t *testing.T) {
	cases := []struct {
		name           string
		projectEnabled bool
		rdEnabled      bool
		method         string
		path           string
		operation      string
		wantErr        int
	}{
		{"项目停用拒绝项目读取", false, false, "GET", "/internal/v1/projects", "listProjects",
			specconst.DependencyDown},
		{"项目停用拒绝研发写入", false, true, "POST",
			"/internal/v1/requirements/r-1/spec-bindings", "createSpecBinding", specconst.DependencyDown},
		{"研发停用返回停用态而非伪空追溯", true, false, "GET",
			"/internal/v1/requirements/r-1/traceability", "getTraceability", specconst.PolicyDown},
		{"研发停用时项目域正常服务", true, false, "GET", "/internal/v1/projects", "listProjects", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := integration.NewHarness(tc.projectEnabled, tc.rdEnabled).Handler
			recorder := serve(t, handler, tc.method, tc.path, "", trustedHeaders(tc.operation))
			if tc.wantErr == 0 {
				if recorder.Code != http.StatusOK {
					t.Fatalf("项目域未正常服务：%d %q", recorder.Code, recorder.Body.String())
				}
				return
			}
			if envelopeCode(t, recorder) != tc.wantErr {
				t.Fatalf("期望码 %d，实际 %q", tc.wantErr, recorder.Body.String())
			}
			if recorder.Code != specconst.StatusOf(tc.wantErr) {
				t.Fatal("门禁响应不满足状态等式")
			}
		})
	}
}
