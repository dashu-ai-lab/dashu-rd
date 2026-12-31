package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
)

const repoRoot = "../.."

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot, rel))
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", rel, err)
	}
	return string(body)
}

// 候选默认关闭、台账不提级、正式文档与主规格无改写 diff。
func TestCandidateLedgerStaysPending(t *testing.T) {
	t.Run("代码侧候选恒定关闭", func(t *testing.T) {
		for _, item := range contract.CandidateCatalog {
			if item.Status != contract.GatePending {
				t.Fatalf("候选 %s 状态被提级为 %s", item.Operation, item.Status)
			}
			if contract.CandidateEnabled(item.Operation) {
				t.Fatalf("候选 %s 被启用", item.Operation)
			}
		}
		for _, route := range contract.HostRoutes {
			if route.Candidate {
				t.Fatalf("正式目录出现候选路由 %s", route.Operation)
			}
		}
	})
	t.Run("台账条目逐项仍为 GATE_PENDING", func(t *testing.T) {
		body := readRepoFile(t, "docs/gate-pending.md")
		for _, marker := range []string{"ACCEPTANCE_DIRECTORY_GAPS", "INTERFACE_LINE_SPECS_15",
			"CROSS_DOMAIN_ID_MAPPING", "MACHINE_DRAFT_UNSIGNED", "START_INDEX_RUN_COMPAT",
			"SEQ_11_READONLY_ANALYSIS", "DEFERRED_SCOPE", "RC_G1_RC_G5", "RDDB_Q1_Q5_G1_G3",
			"P0_12_P1_12_REL", "JOINT_REVIEW_3A_3G", "TWO_DB_FORMAL_ROLES"} {
			if !strings.Contains(body, "| `"+marker+"` |") {
				t.Fatalf("台账缺少条目 %s", marker)
			}
		}
		if strings.Contains(body, "GATE_APPROVED") || strings.Contains(body, "已解除") {
			t.Fatal("台账出现提级或放行声明")
		}
	})
	t.Run("六类冲突台账齐全且单列 schema.sql 差异", func(t *testing.T) {
		body := readRepoFile(t, "docs/conflict-register.md")
		for _, category := range []string{"归属冲突", "方案候选状态冲突", "目录口径冲突",
			"协议待联签", "门禁冲突", "历史证据冲突"} {
			if !strings.Contains(body, "| "+category+" |") {
				t.Fatalf("冲突台账缺少类别 %s", category)
			}
		}
		if !strings.Contains(body, "schema.sql` 唯一入口与 02 §1 旧口径差异") {
			t.Fatal("未单列 schema.sql 唯一入口与 02 §1 差异")
		}
		if !strings.Contains(body, "8.3 设计侧判据核对") {
			t.Fatal("缺少设计侧判据核对")
		}
	})
	t.Run("不写入集中索引与第二权威", func(t *testing.T) {
		cases := []string{"index_run", "index_generation", "startIndexRun", "gomonkey",
			"openspec/specs/ 主规格已合并"}
		for _, name := range cases {
			if strings.Contains(readRepoFile(t, "go.mod"), name) {
				t.Fatalf("go.mod 出现 %s", name)
			}
		}
		if strings.Contains(readRepoFile(t, "go.mod"), "require ") {
			t.Fatal("引入第三方依赖，可能形成第二套权威")
		}
	})
	t.Run("严格校验命令可用且不作为放行证据", func(t *testing.T) {
		body := readRepoFile(t, "docs/fixture-blockers.md")
		if !strings.Contains(body, "正式验收") || !strings.Contains(body, "隔离端到端") {
			t.Fatal("证据分级未登记")
		}
	})
}
