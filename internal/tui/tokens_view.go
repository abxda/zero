package tui

import (
	"fmt"
	"strings"
)

// leanTokenStatus is the right side of the status line in a lean session:
//
//	context 8.2K of 262K (3%) │ session 45.1K tokens
//
// "context" is what the next request will carry (it grows with the conversation
// and is what /compact or /new shrink); "session" is everything sent and
// received so far. Narrow terminals keep the context part and drop the rest.
// Empty until the first reply arrives.
func (m model) leanTokenStatus(tier layoutTier, separator string) string {
	if m.usageTracker == nil {
		return ""
	}
	groups := []string{}
	used := m.latestUsageTokens(m.usageTracker.Summary())
	if pct, gaugeUsed, window, style, ok := m.contextFillPercent(); ok {
		text := fmt.Sprintf("context %s of %s (%d%%)", humanCount(gaugeUsed), humanCount(window), pct)
		if tier < tierNarrow {
			text = fmt.Sprintf("context %d%%", pct)
		}
		groups = append(groups, style.Render(text))
	} else if used > 0 {
		groups = append(groups, zeroTheme.muted.Render("context "+humanCount(used)+" tokens"))
	}
	if m.sessionTotalTokens > 0 && tier >= tierNarrow {
		groups = append(groups, zeroTheme.muted.Render("session "+humanCount(m.sessionTotalTokens)+" tokens"))
	}
	return strings.Join(groups, separator)
}

// tokensText backs /tokens: the same counters as the status line, spelled out,
// with what to do when the context fills up.
func (m model) tokensText() string {
	contextValue := "nothing sent yet"
	advice := "Plenty of room."
	if pct, used, window, _, ok := m.contextFillPercent(); ok {
		contextValue = fmt.Sprintf("%s of %s tokens (%d%% full)", groupedCount(used), groupedCount(window), pct)
		switch {
		case pct >= 90:
			advice = "Almost full: run /compact now, or /new to start a fresh conversation."
		case pct >= 75:
			advice = "Getting full: /compact summarizes the conversation and frees space."
		}
	} else if m.usageTracker != nil {
		if used := m.latestUsageTokens(m.usageTracker.Summary()); used > 0 {
			contextValue = groupedCount(used) + " tokens (this model's limit is unknown)"
			advice = "/compact summarizes the conversation and frees space; /new starts fresh."
		}
	}
	mode := "standard prompt and tools"
	if m.lean {
		mode = "lean (compact prompt, " + pluralizeCount(len(m.agentOptions.EnabledTools), "tool", "tools") + ")"
	}
	return renderCommandCardTranscript(commandCard{
		Title:   "Tokens",
		Summary: []string{displayValue(m.modelName, "no model"), mode},
		Sections: []commandCardSection{
			{
				Title: "Context (what the next message carries)",
				Fields: []commandField{
					{Key: "in use", Value: contextValue},
					{Key: "advice", Value: advice},
				},
			},
			{
				Title: "Session (everything so far)",
				Fields: []commandField{
					{Key: "requests", Value: groupedCount(m.sessionRequests)},
					{Key: "sent", Value: groupedCount(m.sessionInputTokens) + " tokens"},
					{Key: "received", Value: groupedCount(m.sessionOutputTokens) + " tokens"},
					{Key: "total", Value: groupedCount(m.sessionTotalTokens) + " tokens"},
				},
			},
		},
		Actions: []string{"/compact free context space", "/new start a fresh conversation"},
	})
}

// groupedCount renders an exact count with thousands separators (12,345).
func groupedCount(n int) string {
	if n < 0 {
		n = 0
	}
	digits := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}
