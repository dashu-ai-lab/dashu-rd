package infrastructure

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/contract"
	"github.com/dashu-ai-lab/dashu-rd/internal/rd/domain"
)

// 研发库仓储只保存稳定引用，按作用域隔离且不与项目库共享事务。
func TestStoreScopeIsolation(t *testing.T) {
	store := NewStore()
	first := contract.Scope{Tenant: "t1", Environment: "e1", Actor: "a1"}
	second := contract.Scope{Tenant: "t2", Environment: "e1", Actor: "a1"}
	binding := domain.SpecBinding{Scope: first, ID: "b-1", RequirementID: "r-1",
		VersionID: "r-1-v1", Digest: contract.Digest("a"), State: domain.BindingActive}
	t.Run("写入并回读稳定引用", func(t *testing.T) {
		if err := store.PutBinding(binding); err != nil {
			t.Fatal(err)
		}
		got, ok := store.Binding(first, "r-1", "b-1")
		if !ok || got.ID != "b-1" {
			t.Fatal("绑定未持久化")
		}
	})
	t.Run("另一租户不可见", func(t *testing.T) {
		if _, ok := store.Binding(second, "r-1", "b-1"); ok {
			t.Fatal("跨租户读到绑定")
		}
	})
	t.Run("源事件去重与命令回执独立键域", func(t *testing.T) {
		relation := domain.TraceRelation{Scope: first, SourceEventID: "event-1",
			RequirementID: "r-1", Kind: domain.KindTask, RelationRef: "t-1"}
		if err := store.PutRelation(relation); err != nil {
			t.Fatal(err)
		}
		if _, ok := store.Relation(first, "event-1"); !ok {
			t.Fatal("源事件去重坐标未持久化")
		}
		if _, ok := store.Relation(second, "event-1"); ok {
			t.Fatal("跨作用域复用源事件")
		}
		record := contract.OperationRecord{Scope: first.Key(), Key: "e1/t1/a1/TRACE/event-1",
			State: contract.CommandConfirmed, Status: contract.StatusOK}
		if err := store.PutOperation(record); err != nil {
			t.Fatal(err)
		}
		if _, ok := store.LookupOperation(record.Key); !ok {
			t.Fatal("本域命令回执未持久化")
		}
	})
}
