package ai

import "strings"

// Price 是模型单价（元 / 百万 token）。CachedInput 为缓存命中输入价。
type Price struct {
	Input       float64
	CachedInput float64
	Output      float64
}

// ModelPrices 内置估算价（可覆盖）；未收录模型走 DefaultPrice。
var ModelPrices = map[string]Price{
	"deepseek-chat":    {Input: 2, CachedInput: 0.5, Output: 8},
	"deepseek-reasoner": {Input: 4, CachedInput: 1, Output: 16},
	"deepseek-flash":    {Input: 1, CachedInput: 0.25, Output: 4},
	"deepseek-v4-pro":   {Input: 4, CachedInput: 1, Output: 16},
}

// DefaultPrice 未收录模型的回退单价。
var DefaultPrice = Price{Input: 2, CachedInput: 0.5, Output: 8}

// EstimateCost 按内置单价估算一次调用费用（元）。
func EstimateCost(model string, u Usage) float64 {
	return EstimateCostWithPrices(model, u, nil)
}

// EstimateCostWithPrices 用自定义价表估算（prices 为空或某模型未收录时回退内置表/默认价）。
func EstimateCostWithPrices(model string, u Usage, prices map[string]Price) float64 {
	p, ok := prices[strings.ToLower(strings.TrimSpace(model))]
	if !ok {
		p, ok = ModelPrices[strings.ToLower(strings.TrimSpace(model))]
	}
	if !ok {
		p = DefaultPrice
	}
	cached := u.CachedTokens
	if cached > u.PromptTokens {
		cached = u.PromptTokens
	}
	return float64(u.PromptTokens-cached)/1e6*p.Input +
		float64(cached)/1e6*p.CachedInput +
		float64(u.CompletionTokens)/1e6*p.Output
}
