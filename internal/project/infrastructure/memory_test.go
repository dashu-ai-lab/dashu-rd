package infrastructure

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/project/domain"
)

// 项目库内存仓储按作用域组合键隔离，不与研发库共享事实。
func TestStoreScopeIsolation(t *testing.T) {
	store := NewStore()
	first := contract.Scope{Tenant: "t1", Environment: "e1", Actor: "a1"}
	second := contract.Scope{Tenant: "t2", Environment: "e1", Actor: "a1"}
	project := domain.Project{Scope: first, ID: "p-1", TeamRef: "team-1",
		OwnerRef: "a1", Revision: 1, State: domain.StateActive}
	t.Run("写入并回读本域事实", func(t *testing.T) {
		if err := store.PutProject(project); err != nil {
			t.Fatal(err)
		}
		got, ok := store.Project(first, "p-1")
		if !ok || got.ID != "p-1" {
			t.Fatal("项目聚合未持久化")
		}
	})
	t.Run("另一租户不可见", func(t *testing.T) {
		if _, ok := store.Project(second, "p-1"); ok {
			t.Fatal("跨租户读到项目事实")
		}
	})
	t.Run("命令回执按作用域键域去重", func(t *testing.T) {
		record := contract.OperationRecord{Scope: first.Key(), Key: "e1/t1/a1/PROJECT_CREATE/key-1",
			State: contract.CommandConfirmed, Status: 201}
		if err := store.PutOperation(record); err != nil {
			t.Fatal(err)
		}
		if _, ok := store.LookupOperation(record.Key); !ok {
			t.Fatal("命令回执未持久化")
		}
		if _, ok := store.LookupOperation("e1/t2/a1/PROJECT_CREATE/key-1"); ok {
			t.Fatal("跨作用域复用命令回执")
		}
	})
}
