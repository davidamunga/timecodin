package api

import (
	"regexp"
	"strings"

	"github.com/davidamunga/timecodin/internal/store"
)

// modelPrice is US dollars per million tokens at list API prices.
type modelPrice struct{ input, output, cacheWrite, cacheRead float64 }

// modelPrices holds list prices for models coding agents commonly run.
// A dated name such as "claude-opus-4-5-20251101" matches too; a version not
// listed, such as a later "claude-opus-5-9", has no price rather than a wrong
// one. Cache writes are the 5-minute rate (1.25x input). Haiku 5.5 costs more
// for prompts over 100,000 tokens, which a session's totals can't tell.
// From https://platform.claude.com/docs/en/about-claude/pricing, December 2026.
var modelPrices = map[string]modelPrice{
	"claude-fable-5-2":  {8, 40, 10, 0.20},
	"claude-mythos-5-2": {8, 40, 10, 0.20},
	"claude-fable-5-1":  {10, 50, 12.5, 0.25},
	"claude-mythos-5-1": {10, 50, 12.5, 0.25},
	"claude-fable-5":    {10, 50, 12.5, 1},
	"claude-mythos-5":   {10, 50, 12.5, 1},
	"claude-opus-5-6":   {4, 20, 5, 0.20},
	"claude-opus-5-5":   {4, 20, 5, 0.20},
	"claude-opus-5":     {5, 25, 6.25, 0.50},
	"claude-opus-4-8":   {5, 25, 6.25, 0.50},
	"claude-opus-4-7":   {5, 25, 6.25, 0.50},
	"claude-opus-4-6":   {5, 25, 6.25, 0.50},
	"claude-opus-4-5":   {5, 25, 6.25, 0.50},
	"claude-opus-4-1":   {15, 75, 18.75, 1.50},
	"claude-opus-4":     {15, 75, 18.75, 1.50},
	"claude-sonnet-5-6": {2, 10, 2.5, 0.10},
	"claude-sonnet-5-5": {2, 10, 2.5, 0.10},
	"claude-sonnet-5":   {2, 10, 2.5, 0.20},
	"claude-sonnet-4-6": {3, 15, 3.75, 0.30},
	"claude-sonnet-4-5": {3, 15, 3.75, 0.30},
	"claude-sonnet-4":   {3, 15, 3.75, 0.30},
	"claude-haiku-5-5":  {0.10, 0.50, 0.125, 0.01},
	"claude-haiku-4-5":  {1, 5, 1.25, 0.10},

	// OpenAI's, for Codex. Cache writes are the 30-minute rate; before GPT-5.6
	// they cost the same as other input. A request over 272,000 tokens costs
	// more, which a session's totals can't tell.
	// From https://developers.openai.com/api/docs/pricing, December 2026.
	"gpt-6.3-astra": {8, 40, 10, 0.4},
	"gpt-6.2-astra": {8, 40, 10, 0.4},
	"gpt-6-astra":   {10, 50, 12.5, 1},
	"gpt-6.2-sol":   {2, 10, 2.5, 0.1},
	"gpt-6.1-sol":   {2, 10, 2.5, 0.1},
	"gpt-6-sol":     {2, 10, 2.5, 0.2},
	"gpt-6.1-terra": {1, 5, 1.25, 0.05},
	"gpt-6-luna":    {0.1, 0.5, 0.125, 0.01},
	"gpt-5.6-sol":   {5, 30, 6.25, 0.5},
	"gpt-5.6-terra": {2, 12, 2.5, 0.2},
	"gpt-5.6-luna":  {0.2, 1.2, 0.25, 0.02},
	"gpt-5.5":       {5, 30, 5, 0.5},
	"gpt-5.4":       {2.5, 15, 2.5, 0.25},
	"gpt-5.4-mini":  {0.75, 4.5, 0.75, 0.075},
	"gpt-5.4-nano":  {0.2, 1.25, 0.2, 0.02},
	"gpt-5.3-codex": {1.75, 14, 1.75, 0.175},
	"gpt-5.2":       {1.75, 14, 1.75, 0.175},
	"gpt-5.1":       {1.25, 10, 1.25, 0.125},
}

// otherVersion is what follows a name when it is really another model's: a
// digit, or a minor version of one or two digits. A date has eight.
var otherVersion = regexp.MustCompile(`^(\d|-\d{1,2}(\D|$))`)

// gptDate is all that may follow the name of a GPT model: "gpt-5.4-mini" and
// "gpt-5.4-pro" are not dearer or cheaper ways to say "gpt-5.4".
var gptDate = regexp.MustCompile(`^(-\d{4}-\d{2}-\d{2})?$`)

// priceFor finds a model's price. Cloud prefixes such as
// "us.anthropic.claude-..." or "openai/gpt-..." are ignored.
func priceFor(model string) (modelPrice, bool) {
	m := strings.ToLower(model)
	if i := strings.Index(m, "claude-"); i > 0 {
		m = m[i:]
	}
	if i := strings.LastIndex(m, "gpt-"); i >= 0 {
		m = m[i:]
		for k, p := range modelPrices {
			if rest, ok := strings.CutPrefix(m, k); ok && gptDate.MatchString(rest) {
				return p, true
			}
		}
		return modelPrice{}, false
	}
	best, found := "", false
	for k := range modelPrices {
		if strings.HasPrefix(m, k) && !otherVersion.MatchString(m[len(k):]) && len(k) > len(best) {
			best, found = k, true
		}
	}
	return modelPrices[best], found
}

// usageCost estimates what the tokens would cost at list API prices. ok is
// false when the model's price is not known.
func usageCost(model string, u store.AgentUsage) (cost float64, ok bool) {
	p, ok := priceFor(model)
	if !ok {
		return 0, false
	}
	return (float64(u.Input)*p.input + float64(u.Output)*p.output + float64(u.CacheWrite)*p.cacheWrite + float64(u.CacheRead)*p.cacheRead) / 1e6, true
}
