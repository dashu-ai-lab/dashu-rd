package domain

import "testing"

// 七态业务阶段与执行状态分离：任务终态不参与本域状态图。
func TestStageMachine(t *testing.T) {
	stages := []string{StageUnassigned, StageReady, StageInProgress,
		StageAwaitingAcceptance, StagePaused, StageCancelled, StageClosed}
	cases := []struct {
		name string
		from string
		to   string
		want bool
	}{
		{"待分派到就绪", StageUnassigned, StageReady, true},
		{"待分派不直接关闭", StageUnassigned, StageClosed, false},
		{"就绪到进行中", StageReady, StageInProgress, true},
		{"执行者失效转待分派", StageInProgress, StageUnassigned, true},
		{"成功但人工未验收不关闭", StageInProgress, StageClosed, false},
		{"待验收到进行中补证", StageAwaitingAcceptance, StageInProgress, true},
		{"具名决定后关闭", StageAwaitingAcceptance, StageClosed, true},
		{"暂停后恢复就绪", StagePaused, StageReady, true},
		{"取消后重开待分派", StageCancelled, StageUnassigned, true},
		{"关闭后重开待分派", StageClosed, StageUnassigned, true},
		{"关闭后不复活执行态", StageClosed, StageInProgress, false},
		{"未知阶段不迁移", "TASK_SUCCEEDED", StageClosed, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanTransition(tc.from, tc.to); got != tc.want {
				t.Fatalf("%s → %s = %v，期望 %v", tc.from, tc.to, got, tc.want)
			}
		})
	}
	t.Run("恰好七态", func(t *testing.T) {
		if len(transitions) != len(stages) {
			t.Fatalf("状态轴数量 %d，期望 7", len(transitions))
		}
		for _, stage := range stages {
			if !IsStage(stage) {
				t.Fatalf("阶段 %s 未登记", stage)
			}
		}
		if IsStage("EXECUTION_DONE") {
			t.Fatal("执行状态混入业务阶段")
		}
	})
	t.Run("强 ETag 绑定同一对象与修订", func(t *testing.T) {
		if ETag("r-1", 1) == ETag("r-1", 2) || ETag("r-1", 1) == ETag("r-2", 1) {
			t.Fatal("强标签未绑定修订或对象")
		}
	})
}
