package contract

import (
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

func codeOf(err error) int {
	code, _, _ := specconst.CodeOf(err)
	return code
}

// 分档校验按附件 §1 拒绝非规范 id／键／摘要／提交与越界分页。
func TestValidateLimits(t *testing.T) {
	cases := []struct {
		name string
		call func() error
		want int
	}{
		{"合法 id", func() error { return ValidateID("p-1.2:A") }, 0},
		{"空 id", func() error { return ValidateID("") }, specconst.Invalid},
		{"含空白 id", func() error { return ValidateID("p 1") }, specconst.Invalid},
		{"超长 id", func() error { return ValidateID(strings.Repeat("a", MaxIDChars+1)) }, specconst.Invalid},
		{"合法键", func() error { return ValidateKey("key-1.a:b") }, 0},
		{"缺键", func() error { return ValidateKey("") }, specconst.Missing},
		{"非 ASCII 键", func() error { return ValidateKey("键") }, specconst.Invalid},
		{"合法摘要", func() error { return ValidateDigest(Digest("a")) }, 0},
		{"短摘要", func() error { return ValidateDigest("sha256:abc") }, specconst.Invalid},
		{"大写摘要", func() error { return ValidateDigest("sha256:" + strings.Repeat("A", 64)) },
			specconst.Invalid},
		{"完整对象 ID", func() error { return ValidateCommit(strings.Repeat("a", 40)) }, 0},
		{"分支名代替对象 ID", func() error { return ValidateCommit("ai/task-123/r2") }, specconst.Invalid},
		{"UUID v4", func() error {
			return ValidateUUIDv4("9f1c2e3a-4b5d-4c6e-8f70-1a2b3c4d5e6f")
		}, 0},
		{"UUID 版本错误", func() error {
			return ValidateUUIDv4("9f1c2e3a-4b5d-1c6e-8f70-1a2b3c4d5e6f")
		}, specconst.Invalid},
		{"单个强标签", func() error { _, err := ValidateIfMatch(`"p-1-2"`); return err }, 0},
		{"缺标签", func() error { _, err := ValidateIfMatch(""); return err }, specconst.Missing},
		{"弱标签", func() error { _, err := ValidateIfMatch(`W/"p-1-2"`); return err }, specconst.Invalid},
		{"标签列表", func() error { _, err := ValidateIfMatch(`"a","b"`); return err }, specconst.Invalid},
		{"通配符", func() error { _, err := ValidateIfMatch("*"); return err }, specconst.Invalid},
		{"short 越界", func() error { return ValidateShort(strings.Repeat("x", MaxShort+1)) }, specconst.Invalid},
		{"text 越界", func() error { return ValidateText(strings.Repeat("x", MaxText+1)) }, specconst.Invalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if tc.want == 0 {
				if err != nil {
					t.Fatalf("合法输入被拒：%v", err)
				}
				return
			}
			if err == nil || codeOf(err) != tc.want {
				t.Fatalf("期望码 %d，实际 %v", tc.want, err)
			}
		})
	}
	t.Run("limit 缺省与边界", func(t *testing.T) {
		cases := []struct {
			value int
			want  int
			code  int
		}{
			{0, DefaultLimit, 0}, {1, 1, 0}, {MaxLimit, MaxLimit, 0},
			{MaxLimit + 1, 0, specconst.Invalid}, {-1, 0, specconst.Invalid},
		}
		for _, tc := range cases {
			got, err := ValidateLimit(tc.value)
			if got != tc.want || (err != nil && codeOf(err) != tc.code) {
				t.Fatalf("limit=%d 得到 %d %v", tc.value, got, err)
			}
		}
	})
	t.Run("路径排序去重与摘要稳定", func(t *testing.T) {
		paths := NormalizePaths([]string{"b", "a", "b", ""})
		if len(paths) != 2 || paths[0] != "a" || paths[1] != "b" {
			t.Fatalf("路径规范化失败：%v", paths)
		}
		if Digest("a", "b") != Digest("a", "b") || Digest("a", "b") == Digest("ab") {
			t.Fatal("摘要不满足规范化或字段分隔")
		}
		if err := ValidateDigest(Digest("a")); err != nil {
			t.Fatalf("摘要格式与校验不一致：%v", err)
		}
	})
}

// 严格解码拒绝未知字段、重复键、尾随正文与超长报文，且不触发业务写入。
func TestStrictDecode(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	cases := []struct {
		name string
		body string
		want int
	}{
		{"合法报文", `{"name":"项目"}`, 0},
		{"未知字段", `{"name":"项目","extra":1}`, specconst.InvalidFormat},
		{"重复键", `{"name":"项目","name":"另一项目"}`, specconst.InvalidFormat},
		{"嵌套重复键", `{"name":"项目","nested":{"a":1,"a":2}}`, specconst.InvalidFormat},
		{"尾随正文", `{"name":"项目"}{"name":"x"}`, specconst.InvalidFormat},
		{"截断报文", `{"name":`, specconst.InvalidFormat},
		{"超长报文", `{"name":"` + strings.Repeat("x", MaxJSONBytes) + `"}`, specconst.InvalidFormat},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var target payload
			err := StrictDecode(strings.NewReader(tc.body), &target)
			if tc.want == 0 {
				if err != nil || target.Name != "项目" {
					t.Fatalf("合法报文解码失败：%v %+v", err, target)
				}
				return
			}
			if err == nil || codeOf(err) != tc.want {
				t.Fatalf("期望码 %d，实际 %v", tc.want, err)
			}
		})
	}
	t.Run("DecodeBytes 复用同一语义", func(t *testing.T) {
		var target payload
		if err := DecodeBytes([]byte(`{"name":"x","name":"y"}`), &target); err == nil {
			t.Fatal("重复键未被拒绝")
		}
		var valid payload
		if err := DecodeBytes([]byte(`{"name":"项目"}`), &valid); err != nil || valid.Name != "项目" {
			t.Fatalf("DecodeBytes 未复用严格解码：%v %+v", err, valid)
		}
	})
}

// Scope 组合键由可信上下文给出，不接受报文自报身份。
func TestScopeKey(t *testing.T) {
	t.Run("三元组参与键域", func(t *testing.T) {
		first := Scope{Tenant: "t", Environment: "e", Actor: "a"}.Key()
		second := Scope{Tenant: "t", Environment: "e", Actor: "b"}.Key()
		if first == second || !strings.Contains(first, "e/t/a") {
			t.Fatalf("作用域键域不区分主体：%s %s", first, second)
		}
	})
}
