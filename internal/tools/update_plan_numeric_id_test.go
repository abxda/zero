package tools

import (
	"encoding/json"
	"testing"
)

func TestParsePlanItemsCoercesNumericIDs(t *testing.T) {
	plan, err := parsePlanItems([]any{
		map[string]any{"id": float64(1), "content": "inspect", "status": "completed"},
		map[string]any{"id": 2, "content": "write", "status": "in_progress"},
		map[string]any{"id": json.Number("3"), "content": "verify"},
		map[string]any{"id": "four", "content": "report"},
		map[string]any{"content": "auto-numbered"},
	})
	if err != nil {
		t.Fatalf("parsePlanItems returned error: %v", err)
	}
	want := []string{"1", "2", "3", "four", "5"}
	if len(plan) != len(want) {
		t.Fatalf("got %d items, want %d", len(plan), len(want))
	}
	for i, id := range want {
		if plan[i].ID != id {
			t.Errorf("item %d id = %q, want %q", i+1, plan[i].ID, id)
		}
	}
}

func TestParsePlanItemsStillRejectsNonScalarID(t *testing.T) {
	if _, err := parsePlanItems([]any{map[string]any{"id": []any{"x"}, "content": "bad"}}); err == nil {
		t.Fatal("expected an error for an array id")
	}
}
