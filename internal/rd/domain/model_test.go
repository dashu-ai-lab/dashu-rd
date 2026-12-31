package domain

import "testing"

// 八类关系、证据类条件必填、交付轮次与公开固定 kind 映射。
func TestRelationKindsAndPublicProjection(t *testing.T) {
	kinds := []string{KindTask, KindApproval, KindCommit, KindPR,
		KindCheck, KindTest, KindArtifact, KindAcceptance}
	t.Run("恰好八类关系", func(t *testing.T) {
		if len(relationKinds) != len(kinds) {
			t.Fatalf("关系种类 %d，期望 8", len(relationKinds))
		}
		for _, kind := range kinds {
			if !IsRelationKind(kind) {
				t.Fatalf("关系 %s 未登记", kind)
			}
		}
		if IsRelationKind("INDEX") || IsRelationKind("DEPLOYMENT") {
			t.Fatal("历史或公开枚举混入私有关系")
		}
	})
	t.Run("证据类与交付类判定", func(t *testing.T) {
		for _, kind := range []string{KindCommit, KindPR, KindCheck, KindTest,
			KindArtifact, KindAcceptance} {
			if !IsEvidenceKind(kind) || !IsDeliveryKind(kind) {
				t.Fatalf("证据类 %s 判定错误", kind)
			}
		}
		for _, kind := range []string{KindTask, KindApproval} {
			if IsEvidenceKind(kind) || IsDeliveryKind(kind) {
				t.Fatalf("非证据类 %s 被当作交付", kind)
			}
		}
	})
	cases := []struct {
		name     string
		kind     string
		testFact bool
		want     string
	}{
		{"Commit 投影 COMMIT", KindCommit, false, "COMMIT"},
		{"PR 投影 REVIEW", KindPR, false, "REVIEW"},
		{"非测试类 CHECK 不生成证据", KindCheck, false, ""},
		{"测试类 CHECK 投影 TEST", KindCheck, true, "TEST"},
		{"非测试类 TEST 不生成证据", KindTest, false, ""},
		{"测试类 TEST 投影 TEST", KindTest, true, "TEST"},
		{"验收投影 ACCEPTANCE", KindAcceptance, false, "ACCEPTANCE"},
		{"成果投影 ARTIFACT", KindArtifact, false, "ARTIFACT"},
		{"任务关系只投影 ID 列表", KindTask, true, ""},
		{"审批关系只投影 ID 列表", KindApproval, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PublicKind(tc.kind, tc.testFact); got != tc.want {
				t.Fatalf("PublicKind(%s,%v)=%q，期望 %q", tc.kind, tc.testFact, got, tc.want)
			}
		})
	}
	t.Run("完备性与影响分类取值", func(t *testing.T) {
		if CompletenessComplete == CompletenessNotReady || ImpactUnconfirmed == ImpactModify {
			t.Fatal("完备性或影响分类取值混同")
		}
		if BindingActive == BindingSuperseded || RefActive == RefUnbound {
			t.Fatal("绑定或引用状态混同")
		}
	})
}
