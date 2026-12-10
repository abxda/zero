package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Twigpine/zero/internal/zeroruntime"
)

func leanTokensModel(t *testing.T, lean bool) model {
	t.Helper()
	m := newModel(context.Background(), Options{ModelName: "local-model", Lean: lean, ContextWindowHint: 200000})
	m.width = 140
	return m
}

func TestGroupedCount(t *testing.T) {
	for n, want := range map[int]string{0: "0", 7: "7", 999: "999", 1000: "1,000", 12345: "12,345", 1234567: "1,234,567", -5: "0"} {
		if got := groupedCount(n); got != want {
			t.Errorf("groupedCount(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLeanStatusLineShowsContextAndSessionTokensInWords(t *testing.T) {
	m := leanTokensModel(t, true)
	m, _ = m.recordUsageEvent("local-model", zeroruntime.Usage{InputTokens: 2000, OutputTokens: 100})
	m, _ = m.recordUsageEvent("local-model", zeroruntime.Usage{InputTokens: 2400, OutputTokens: 200})

	line := ansi.Strip(m.statusLine(140))
	for _, want := range []string{"lean", "context 2.6K of 200K (1%)", "session 4.7K tokens"} {
		if !strings.Contains(line, want) {
			t.Errorf("lean status line %q is missing %q", line, want)
		}
	}
	if m.sessionRequests != 2 || m.sessionInputTokens != 4400 || m.sessionOutputTokens != 300 || m.sessionTotalTokens != 4700 {
		t.Errorf("session counters = %d requests, %d in, %d out, %d total", m.sessionRequests, m.sessionInputTokens, m.sessionOutputTokens, m.sessionTotalTokens)
	}
}

func TestStandardStatusLineIsUnchangedByLeanCounters(t *testing.T) {
	m := leanTokensModel(t, false)
	m, _ = m.recordUsageEvent("local-model", zeroruntime.Usage{InputTokens: 2000, OutputTokens: 100})
	line := ansi.Strip(m.statusLine(140))
	if strings.Contains(line, "session ") || strings.Contains(line, "lean") || strings.Contains(line, "context ") {
		t.Errorf("a standard session must keep the upstream status line, got %q", line)
	}
}

func TestTokensCommandReportsSessionAndContext(t *testing.T) {
	m := leanTokensModel(t, true)
	if text := ansi.Strip(m.tokensText()); !strings.Contains(text, "nothing sent yet") {
		t.Errorf("/tokens before any request should say so, got %q", text)
	}
	m, _ = m.recordUsageEvent("local-model", zeroruntime.Usage{InputTokens: 180000, OutputTokens: 1500})
	text := ansi.Strip(m.tokensText())
	for _, want := range []string{"181,500 of 200,000 tokens (91% full)", "Almost full", "/compact", "180,000 tokens", "1,500 tokens", "lean"} {
		if !strings.Contains(text, want) {
			t.Errorf("/tokens output is missing %q:\n%s", want, text)
		}
	}
}

func TestContextWindowHintOnlyAppliesToTheLaunchModel(t *testing.T) {
	m := leanTokensModel(t, true)
	if got := m.modelContextWindow("local-model"); got != 200000 {
		t.Errorf("launch model window = %d, want the hint 200000", got)
	}
	if got := m.modelContextWindow("another-unknown-model"); got != 0 {
		t.Errorf("another model must not inherit the hint, got %d", got)
	}
}
