// Package claim 校验「可核验判断」的最小三要素：有依据、有置信度、有失效条件。
//
// 对应宪法红线⑥：观点（View）与决策（Decision）落库前必须走 Validate，缺一即拒收，
// 避免无依据、无置信度、无失效条件的判断污染观点账 / 决策账。
package claim

import (
	"fmt"
	"strings"
)

// Claim 是最小可核验判断的契约。
type Claim struct {
	// Grounding 是判断所依据的原子观测 / 指标 id，至少一条。
	Grounding []string
	// Confidence 是置信度，取值 [0,1]；nil 表示未给出。
	Confidence *float64
	// InvalidationCondition 是判断失效的条件，必须非空。
	InvalidationCondition string
}

// Validate 校验三要素是否齐备；不全则返回可读错误。
func Validate(c Claim) error {
	if len(c.Grounding) == 0 {
		return fmt.Errorf("观点缺少依据：grounding 至少一条")
	}
	for i, ref := range c.Grounding {
		if strings.TrimSpace(ref) == "" {
			return fmt.Errorf("观点第 %d 条依据为空", i+1)
		}
	}
	if c.Confidence == nil {
		return fmt.Errorf("观点缺少置信度：confidence")
	}
	if *c.Confidence < 0 || *c.Confidence > 1 {
		return fmt.Errorf("置信度必须在 [0,1]，当前 %v", *c.Confidence)
	}
	if strings.TrimSpace(c.InvalidationCondition) == "" {
		return fmt.Errorf("观点缺少失效条件：invalidation_condition")
	}
	return nil
}
