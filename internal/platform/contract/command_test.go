package contract

import (
	"testing"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

type memoryOperations struct {
	records map[string]OperationRecord
}

func (s *memoryOperations) Lookup(key string) (OperationRecord, bool) {
	record, ok := s.records[key]
	return record, ok
}

func (s *memoryOperations) Save(record OperationRecord) error {
	if s.records == nil {
		s.records = map[string]OperationRecord{}
	}
	s.records[record.Key] = record
	return nil
}

// 持久命令同键同参恢复原回执，同键异参 409002，未决保持待核对。
func TestRunnerIdempotency(t *testing.T) {
	scope := Scope{Tenant: "t", Environment: "e", Actor: "a"}
	cmd := Command{Scope: scope, Kind: KindProjectCreateForTest, Key: "key-1", Digest: Digest("a", "b")}
	result := Result{Status: StatusCreated, Data: map[string]any{"project_id": "p-1"},
		Location: "/internal/v1/projects/p-1", ETag: `"p-1-1"`}
	t.Run("同键同参恢复原回执", func(t *testing.T) {
		store := &memoryOperations{}
		runner := NewRunner(store)
		calls := 0
		first, err := runner.Run(cmd, func() (Result, error) {
			calls++
			return result, nil
		})
		if err != nil || first.Status != StatusCreated {
			t.Fatalf("首次执行失败：%v", err)
		}
		again, err := runner.Run(cmd, func() (Result, error) {
			calls++
			return Result{}, nil
		})
		if err != nil || calls != 1 {
			t.Fatalf("同键同参重复执行业务写，调用数 %d", calls)
		}
		if again.Status != result.Status || again.Location != result.Location || again.ETag != result.ETag {
			t.Fatalf("原回执未完整恢复：%+v", again)
		}
	})
	t.Run("同键异参拒绝且不改状态", func(t *testing.T) {
		store := &memoryOperations{}
		runner := NewRunner(store)
		if _, err := runner.Run(cmd, func() (Result, error) { return result, nil }); err != nil {
			t.Fatal(err)
		}
		changed := cmd
		changed.Digest = Digest("a", "c")
		_, err := runner.Run(changed, func() (Result, error) {
			t.Fatal("异参仍执行业务写")
			return Result{}, nil
		})
		if codeOf(err) != specconst.KeyMismatch {
			t.Fatalf("期望 409002，实际 %v", err)
		}
		if len(store.records) != 1 || store.records[scope.Key()+"/"+cmd.Kind+"/"+cmd.Key].Digest != cmd.Digest {
			t.Fatal("原命令状态被覆盖")
		}
	})
	t.Run("未决命令失败关闭且不换键", func(t *testing.T) {
		store := &memoryOperations{}
		runner := NewRunner(store)
		if err := runner.MarkReconciling(cmd); err != nil {
			t.Fatal(err)
		}
		_, err := runner.Run(cmd, func() (Result, error) {
			t.Fatal("未决命令重新执行业务写")
			return Result{}, nil
		})
		if codeOf(err) != specconst.DependencyDown {
			t.Fatalf("期望失败关闭，实际 %v", err)
		}
		if len(store.records) != 1 {
			t.Fatal("登记了第二套命令权威")
		}
	})
}

// 非法键与业务拒绝后的状态与副作用。
func TestRunnerRejection(t *testing.T) {
	scope := Scope{Tenant: "t", Environment: "e", Actor: "a"}
	cmd := Command{Scope: scope, Kind: KindProjectCreateForTest,
		Key: "key-1", Digest: Digest("a", "b")}
	t.Run("非法键与拒绝后状态", func(t *testing.T) {
		runner := NewRunner(&memoryOperations{})
		bad := cmd
		bad.Key = "非法键"
		_, err := runner.Run(bad, func() (Result, error) {
			t.Fatal("非法键仍执行业务写")
			return Result{}, nil
		})
		if codeOf(err) != specconst.Invalid {
			t.Fatalf("期望 400003，实际 %v", err)
		}
		fnErr := specconst.New(specconst.ConflictState)
		_, err = runner.Run(cmd, func() (Result, error) { return Result{}, fnErr })
		if codeOf(err) != specconst.ConflictState {
			t.Fatalf("业务拒绝未按原码上抛：%v", err)
		}
	})
}

// 命令类别只是测试夹具的具名常量，避免散落魔幻字符串。
const KindProjectCreateForTest = "PROJECT_CREATE"
