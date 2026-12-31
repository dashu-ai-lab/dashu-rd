package contract

import (
	"sync"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 持久命令状态；RECONCILING 不得当作未执行或已清理。
const (
	CommandPending     = "PENDING"
	CommandConfirmed   = "CONFIRMED"
	CommandRejected    = "REJECTED"
	CommandReconciling = "RECONCILING"
)

// ErrImmutableVersion 表示不可变版本已存在，禁止原地更新或复用序号。
var ErrImmutableVersion = specconst.New(specconst.ConflictState)

// OperationRecord 是两域 *_operation 表的公共持久命令形状。
type OperationRecord struct {
	Scope       string
	Actor       string
	Kind        string
	Key         string
	Digest      string
	State       string
	Status      int
	Data        any
	Location    string
	ETag        string
	AuditIntent string
	TraceRef    string
}

// OperationStore 由各域仓储实现；键域为「租户＋环境＋可信主体＋操作＋原键」。
type OperationStore interface {
	Lookup(key string) (OperationRecord, bool)
	Save(record OperationRecord) error
}

// Command 是本域命令的输入坐标，规范化摘要绑定路径、原键、Body 与条件头。
type Command struct {
	Scope       Scope
	Kind        string
	Key         string
	Digest      string
	AuditIntent string
	TraceRef    string
}

// Runner 串行裁决同域命令：重复先验权由调用方完成，本结构只负责原键与回执。
type Runner struct {
	mu    sync.Mutex
	store OperationStore
}

// NewRunner 构造命令执行器；仓储由组合根注入，Runner 不自建第二套权威。
func NewRunner(store OperationStore) *Runner {
	return &Runner{store: store}
}

// Run 先验键与摘要，再执行本域条件写，并原子登记稳定回执与最小审计意图。
// 同键同参恢复原回执；同键异参 409002；未决命令保持待核对并失败关闭。
func (r *Runner) Run(cmd Command, fn func() (Result, error)) (Result, error) {
	if err := ValidateKey(cmd.Key); err != nil {
		return Result{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	domainKey := cmd.Scope.Key() + "/" + cmd.Kind + "/" + cmd.Key
	if record, ok := r.store.Lookup(domainKey); ok {
		switch {
		case record.Digest != cmd.Digest:
			return Result{}, specconst.New(specconst.KeyMismatch)
		case record.State == CommandReconciling:
			return Result{}, specconst.New(specconst.DependencyDown)
		case record.State == CommandConfirmed:
			return Result{Status: record.Status, Data: record.Data, Location: record.Location,
				ETag: record.ETag}, nil
		}
	}
	result, err := fn()
	if err != nil {
		return Result{}, err
	}
	record := OperationRecord{
		Scope: cmd.Scope.Key(), Actor: cmd.Scope.Actor, Kind: cmd.Kind, Key: domainKey,
		Digest: cmd.Digest, State: CommandConfirmed, Status: result.Status,
		Data: result.Data, Location: result.Location, ETag: result.ETag,
		AuditIntent: cmd.AuditIntent, TraceRef: cmd.TraceRef,
	}
	if err := r.store.Save(record); err != nil {
		return Result{}, specconst.Wrap(err, specconst.DatabaseDown)
	}
	return result, nil
}

// MarkReconciling 登记已知未决的持久命令，不清除原键、不换键重做。
func (r *Runner) MarkReconciling(cmd Command) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	domainKey := cmd.Scope.Key() + "/" + cmd.Kind + "/" + cmd.Key
	return r.store.Save(OperationRecord{
		Scope: cmd.Scope.Key(), Actor: cmd.Scope.Actor, Kind: cmd.Kind, Key: domainKey,
		Digest: cmd.Digest, State: CommandReconciling, AuditIntent: cmd.AuditIntent,
	})
}
