package dbconn

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 唯一 SQL 入口路径与两库角色围栏，不隐式注册第三方驱动。
func TestSchemaBaselineAndOpen(t *testing.T) {
	cases := []struct {
		name   string
		domain string
		want   string
	}{
		{"项目库", "project_management", "database/project_management/schema.sql"},
		{"研发协作库", "rd_collaboration", "database/rd_collaboration/schema.sql"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SchemaBaseline(tc.domain); got != tc.want {
				t.Fatalf("基线路径 %q，期望 %q", got, tc.want)
			}
		})
	}
	t.Run("缺驱动或角色一律带码拒绝", func(t *testing.T) {
		inputs := []struct {
			driver string
			dsn    string
			role   string
		}{
			{"", "", ""}, {"pgx", "", "role"}, {"pgx", "dsn", ""}, {"pgx", "dsn", "role"},
		}
		for _, input := range inputs {
			db, err := Open(input.driver, input.dsn, input.role)
			if db != nil || err == nil {
				t.Fatal("未注册驱动或角色时仍打开连接")
			}
			if code, message, ok := specconst.CodeOf(err); !ok ||
				code != specconst.DatabaseDown || message == "" {
				t.Fatalf("拒绝缺码或描述：%v", err)
			}
		}
	})
}
