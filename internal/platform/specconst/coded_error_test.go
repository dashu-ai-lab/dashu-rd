package specconst

import (
	"errors"
	"strings"
	"testing"
)

// 已登记码与安全描述必须成对出现，且不泄露原因链原文。
func TestRegisteredCodes(t *testing.T) {
	cases := []struct {
		name   string
		code   int
		status int
	}{
		{"格式错误", InvalidFormat, HTTPBadRequest},
		{"缺必填", Missing, HTTPBadRequest},
		{"参数非法", Invalid, HTTPBadRequest},
		{"未认证", Unauthorized, HTTPUnauthorized},
		{"凭据过期", Expired, HTTPUnauthorized},
		{"明确无权", Forbidden, HTTPForbidden},
		{"不可见", NotFound, HTTPNotFound},
		{"条件失配", Precondition, HTTPPreconditionFailed},
		{"状态冲突", ConflictState, HTTPConflict},
		{"同键异参", KeyMismatch, HTTPConflict},
		{"并发受限", RateLimited, HTTPTooManyRequests},
		{"频率超限", QuotaExhausted, HTTPTooManyRequests},
		{"内部异常", Internal, HTTPInternal},
		{"数据库不可用", DatabaseDown, HTTPServiceUnavailable},
		{"授权依赖不可用", PolicyDown, HTTPServiceUnavailable},
		{"必需依赖不可用", DependencyDown, HTTPServiceUnavailable},
		{"容量耗尽", CapacityExhaust, HTTPServiceUnavailable},
		{"上游超时", UpstreamTimeout, HTTPGatewayTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !Registered(tc.code) {
				t.Fatalf("编号 %d 未登记", tc.code)
			}
			fault := New(tc.code)
			if fault.Code() != tc.code || fault.Message() == "" {
				t.Fatalf("带码错误缺码或描述：%v", fault)
			}
			if got := StatusOf(tc.code); got != tc.status {
				t.Fatalf("状态映射 %d 得到 %d，期望 %d", tc.code, got, tc.status)
			}
			if tc.code/StatusDivisor != tc.status {
				t.Fatalf("状态等式 floor(code/1000)==HTTP 不成立：%d", tc.code)
			}
			code, message, ok := CodeOf(fault)
			if !ok || code != tc.code || message != fault.Message() {
				t.Fatalf("CodeOf 未沿用原码或描述：%d %s %v", code, message, ok)
			}
		})
	}
}

// 跨层包装沿用原码、保留 Unwrap 原因链，未知编号收敛为内部异常。
func TestWrapAndCodeOf(t *testing.T) {
	cases := []struct {
		name     string
		origin   error
		fallback int
		want     int
	}{
		{"带码仓储错误跨层包装", New(NotFound), DatabaseDown, NotFound},
		{"带码授权错误跨层包装", Fail(Forbidden, errors.New("上游原文")), DependencyDown, Forbidden},
		{"无码裸错误按给定码收敛", errors.New("裸错误原文"), DatabaseDown, DatabaseDown},
		{"未知编号收敛为内部异常", New(999999), DatabaseDown, Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := Wrap(tc.origin, tc.fallback)
			if wrapped.Code() != tc.want {
				t.Fatalf("包装后码 %d，期望 %d", wrapped.Code(), tc.want)
			}
			if wrapped.Unwrap() == nil {
				t.Fatal("原因链未保留")
			}
			if strings.Contains(wrapped.Error(), "上游原文") || strings.Contains(wrapped.Error(), "裸错误原文") {
				t.Fatalf("原因链原文进入可展示文案：%s", wrapped.Error())
			}
		})
	}
	t.Run("原因链可被诊断且不进响应", func(t *testing.T) {
		cause := errors.New("敏感诊断信息")
		fault := Fail(UpstreamTimeout, cause)
		if !errors.Is(fault, cause) {
			t.Fatal("errors.Is 未沿原因链命中")
		}
		var coded *Fault
		if !errors.As(fault, &coded) || coded.Code() != UpstreamTimeout {
			t.Fatal("errors.As 未取回带码错误")
		}
		if strings.Contains(fault.Message(), "敏感") {
			t.Fatal("安全描述泄露原因链")
		}
	})
	t.Run("未知编号不进入登记表", func(t *testing.T) {
		if Registered(999999) {
			t.Fatal("未登记编号被登记")
		}
		if _, _, ok := CodeOf(errors.New("无码")); ok {
			t.Fatal("无码错误被当作带码错误")
		}
		code, _, _ := CodeOf(errors.New("无码"))
		if code != Internal {
			t.Fatalf("无码错误未收敛为 %d", Internal)
		}
	})
}
