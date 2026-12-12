// Package model_test 校验农产品切片的枚举白名单。
package model_test

import (
	"testing"

	"github.com/ccnuzw/agrilysis/internal/model"
)

func TestAgriEnumValidators(t *testing.T) {
	cases := []struct {
		name  string
		valid func(string) bool
		good  []string
		bad   []string
	}{
		{
			name:  "数据来源态",
			valid: model.IsValidAgriDataMode,
			good: []string{
				model.AgriDataModeSimulated, model.AgriDataModeShadow,
				model.AgriDataModeImported, model.AgriDataModeConnected,
			},
			bad: []string{"", "live", "IMPORTED"},
		},
		{
			name:  "观点方向",
			valid: model.IsValidAgriDirection,
			good:  []string{model.AgriDirectionLong, model.AgriDirectionShort, model.AgriDirectionNeutral},
			bad:   []string{"", "up", "LONG"},
		},
		{
			name:  "作者类型",
			valid: model.IsValidAgriAuthor,
			good:  []string{model.AgriAuthorHuman, model.AgriAuthorAI, model.AgriAuthorHybrid},
			bad:   []string{"", "robot", "Human"},
		},
		{
			name:  "决策类型",
			valid: model.IsValidAgriDecisionType,
			good:  []string{model.AgriDecisionPurchase, model.AgriDecisionHedge},
			bad:   []string{"", "lease", "PURCHASE"},
		},
		{
			name:  "决策动作",
			valid: model.IsValidAgriAction,
			good:  []string{model.AgriActionBuy, model.AgriActionSell, model.AgriActionHold, model.AgriActionHedge},
			bad:   []string{"", "fly", "BUY"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, value := range tc.good {
				if !tc.valid(value) {
					t.Errorf("%q 应为合法值", value)
				}
			}
			for _, value := range tc.bad {
				if tc.valid(value) {
					t.Errorf("%q 应被拒绝", value)
				}
			}
		})
	}
}
