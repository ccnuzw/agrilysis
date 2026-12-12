// Package claim_test 校验观点三要素（依据 / 置信度 / 失效条件）的强制非空规则。
package claim_test

import (
	"testing"

	"github.com/ccnuzw/agrilysis/internal/pkg/claim"
)

func validConfidence() *float64 {
	c := 0.72
	return &c
}

func TestValidate(t *testing.T) {
	outOfRange := 1.5
	negative := -0.1
	cases := []struct {
		name    string
		claim   claim.Claim
		wantErr bool
	}{
		{
			name:  "三要素齐备通过",
			claim: claim.Claim{Grounding: []string{"obs-1", "ind-2"}, Confidence: validConfidence(), InvalidationCondition: "现货价连续三日下跌"},
		},
		{name: "缺依据拒绝", claim: claim.Claim{Confidence: validConfidence(), InvalidationCondition: "x"}, wantErr: true},
		{name: "依据为空串拒绝", claim: claim.Claim{Grounding: []string{""}, Confidence: validConfidence(), InvalidationCondition: "x"}, wantErr: true},
		{name: "缺置信度拒绝", claim: claim.Claim{Grounding: []string{"obs-1"}, InvalidationCondition: "x"}, wantErr: true},
		{name: "置信度越上界拒绝", claim: claim.Claim{Grounding: []string{"obs-1"}, Confidence: &outOfRange, InvalidationCondition: "x"}, wantErr: true},
		{name: "置信度为负拒绝", claim: claim.Claim{Grounding: []string{"obs-1"}, Confidence: &negative, InvalidationCondition: "x"}, wantErr: true},
		{name: "缺失效条件拒绝", claim: claim.Claim{Grounding: []string{"obs-1"}, Confidence: validConfidence()}, wantErr: true},
		{name: "纯空白失效条件拒绝", claim: claim.Claim{Grounding: []string{"obs-1"}, Confidence: validConfidence(), InvalidationCondition: " \t\n　"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := claim.Validate(tc.claim)
			if tc.wantErr && err == nil {
				t.Fatal("期望校验失败，但没有报错")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("不期望报错: %v", err)
			}
		})
	}
}
