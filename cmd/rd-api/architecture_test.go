package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/infrastructure/dbconn"
	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 五类架构红线反例必须按预期失败：反向依赖、自调用 HTTP、驱动进领域、
// 模块独立监听/注册、演示适配器进生产装配。
func TestArchitectureRedLines(t *testing.T) {
	cases := []struct {
		name   string
		rel    string
		banned []string
	}{
		{"项目域不导入研发域仓储或应用层", "internal/project", []string{
			"github.com/dashu-ai-lab/dashu-rd/internal/rd/infrastructure",
			"github.com/dashu-ai-lab/dashu-rd/internal/rd/application"}},
		{"研发域不导入项目域仓储或传输层", "internal/rd", []string{
			"github.com/dashu-ai-lab/dashu-rd/internal/project/infrastructure",
			"github.com/dashu-ai-lab/dashu-rd/internal/transport"}},
		{"项目领域不导入数据库驱动或传输层", "internal/project/domain", []string{
			"database/sql", "net/http", "github.com/dashu-ai-lab/dashu-rd/internal/transport"}},
		{"研发领域不导入数据库驱动或传输层", "internal/rd/domain", []string{
			"database/sql", "net/http", "github.com/dashu-ai-lab/dashu-rd/internal/transport"}},
		{"研发域传输不得环回调用自身 HTTP", "internal/rd", []string{
			"http.Get(", "http.Post(", "http.Client{", "ListenAndServe"}},
		{"公共契约不承载业务域事实", "internal/platform/contract", []string{
			"github.com/dashu-ai-lab/dashu-rd/internal/project/domain",
			"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"}},
		{"两库仓储不建跨库 JOIN 或外键", "internal/project/infrastructure", []string{
			"rd_collaboration.", " JOIN ", "REFERENCES rd_collaboration"}},
		{"研发仓储不建跨库 JOIN 或外键", "internal/rd/infrastructure", []string{
			"project_management.", " JOIN ", "REFERENCES project_management"}},
		{"代码不注册集中索引或独立 CI", "internal", []string{
			"index_run", "index_generation", "startIndexRun", "gomonkey"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			matches, err := filepath.Glob(filepath.Join(repoRoot, tc.rel, "**", "*.go"))
			if err != nil {
				t.Fatal(err)
			}
			root, err := filepath.Glob(filepath.Join(repoRoot, tc.rel, "*.go"))
			if err != nil {
				t.Fatal(err)
			}
			files := append(matches, root...)
			if len(files) == 0 {
				t.Fatalf("未找到 %s 下的源码", tc.rel)
			}
			for _, file := range files {
				body := readRepoBody(t, file)
				for _, banned := range tc.banned {
					if strings.Contains(body, banned) {
						t.Fatalf("%s 出现越界依赖 %q", file, banned)
					}
				}
			}
		})
	}
	t.Run("单一组合根与生产权威围栏", func(t *testing.T) {
		assemble := readRepoFile(t, "cmd/rd-api/assemble.go")
		for _, marker := range []string{"func assemble(", "cfg.Mode == ModeIsolated",
			"!external.complete()", "dbconn.Open(cfg.SQLDriver, cfg.ProjectDSN",
			"dbconn.Open(cfg.SQLDriver, cfg.RDDsn", "transport.NewHandler("} {
			if !strings.Contains(assemble, marker) {
				t.Fatalf("组合根缺少 %q", marker)
			}
		}
		if strings.Count(assemble, "http.Server{") != 2 {
			t.Fatal("组合根出现额外监听装配点")
		}
		config := readRepoFile(t, "cmd/rd-api/config.go")
		if !strings.Contains(config, "RD_MODULE_ADDR") || !strings.Contains(config, "RD_MODULE_NACOS") {
			t.Fatal("未拒绝模块环回地址或独立 Nacos 注册")
		}
	})
	t.Run("组内端口交接走应用端口而非仓储直连", func(t *testing.T) {
		harness := readRepoFile(t, "internal/integration/harness.go")
		if !strings.Contains(harness, "type ProjectAuthority struct") ||
			!strings.Contains(harness, "a.Service.CurrentFact(") {
			t.Fatal("组内交接未经过项目域应用端口")
		}
		if strings.Contains(harness, "projectstore.NewPGStore") {
			t.Fatal("隔离装配直连项目域仓储")
		}
	})
}

func readFileBytes(path string) (string, error) {
	body, err := os.ReadFile(path)
	return string(body), err
}

func readRepoBody(t *testing.T, path string) string {
	t.Helper()
	body, err := readFileBytes(path)
	if err != nil {
		t.Fatal(err)
	}
	// 静态红线只判定可执行源码，注释中的口径说明不参与依赖扫描。
	lines := make([]string, 0)
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// 两库独立归属：唯一 schema.sql 入口、无别名、无候选 SQL、无共享角色。
func TestTwoDatabaseRolesAndSchemaBaseline(t *testing.T) {
	t.Run("唯一 SQL 入口与角色围栏", func(t *testing.T) {
		domains := []string{specconst.ProjectDomain, specconst.RDCollabDomain}
		for _, domain := range domains {
			if got := dbconn.SchemaBaseline(domain); got != "database/"+domain+"/schema.sql" {
				t.Fatalf("基线路径 %q 不符合唯一入口", got)
			}
			if _, err := readFileBytes(filepath.Join(repoRoot, dbconn.SchemaBaseline(domain))); err != nil {
				t.Fatalf("缺少 %s 评审稿：%v", domain, err)
			}
		}
		others, err := filepath.Glob(filepath.Join(repoRoot, "database", "**", "*.sql"))
		if err != nil {
			t.Fatal(err)
		}
		root, err := filepath.Glob(filepath.Join(repoRoot, "database", "*.sql"))
		if err != nil {
			t.Fatal(err)
		}
		files := append(others, root...)
		if len(files) != 2 {
			t.Fatalf("SQL 文件应恰好 2 份，实际 %d：%v", len(files), files)
		}
		for _, file := range files {
			if filepath.Base(file) != "schema.sql" {
				t.Fatalf("出现 SQL 别名 %s", file)
			}
		}
	})
	t.Run("无 candidate 或 standalone 第二套基线", func(t *testing.T) {
		for _, rel := range []string{"candidate", "_review/standalone"} {
			matches, err := filepath.Glob(filepath.Join(repoRoot, "**", rel, "*.sql"))
			if err != nil {
				t.Fatal(err)
			}
			if len(matches) > 0 {
				t.Fatalf("出现第二套基线 %v", matches)
			}
		}
	})
	t.Run("仓储 SQL 只引用本域表", func(t *testing.T) {
		project := readRepoFile(t, "internal/project/infrastructure/pgstore.go")
		rd := readRepoFile(t, "internal/rd/infrastructure/pgstore.go")
		if !strings.Contains(project, "project_management.") || strings.Contains(project, "rd_collaboration.") {
			t.Fatal("项目仓储跨库引用")
		}
		if !strings.Contains(rd, "rd_collaboration.") || strings.Contains(rd, "project_management.") {
			t.Fatal("研发仓储跨库引用")
		}
		if strings.Contains(project, "FOREIGN KEY") || strings.Contains(rd, "FOREIGN KEY") {
			t.Fatal("仓储层声明跨库外键")
		}
	})
	t.Run("两库独立连接与最小权限角色", func(t *testing.T) {
		db, err := dbconn.Open("", "", "")
		if err == nil || db != nil {
			t.Fatal("缺驱动或角色时仍打开连接")
		}
		if codeOf(err) != specconst.DatabaseDown {
			t.Fatalf("期望 503001，实际 %v", err)
		}
		if _, message, ok := specconst.CodeOf(err); !ok || message == "" {
			t.Fatal("数据库拒绝缺码或描述")
		}
	})
}
