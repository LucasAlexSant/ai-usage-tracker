package service

import (
	"reflect"
	"testing"
	"time"
)

func TestSummarize(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 10, 0, 0, 0, time.UTC) }
	events := []Event{
		{Tool: "devin", Quantity: 2.5, CostUSD: 0.1, Timestamp: day(3)},
		{Tool: "bedrock", Quantity: 1000, CostUSD: 0.000125, Timestamp: day(20)},
		{Tool: "devin", Quantity: 1.5, CostUSD: 0.2, Timestamp: day(10)},
	}
	latest := day(20)

	want := Summary{
		DeveloperID:  "dev-123",
		Month:        "2026-12",
		TotalCostUSD: 0.300125,
		TotalEvents:  3,
		ByTool: map[string]ToolUsage{
			// Sem arredondar, 0.1 + 0.2 daria 0.30000000000000004.
			"devin":   {Quantity: 4, CostUSD: 0.3, Events: 2},
			"copilot": {},
			"bedrock": {Quantity: 1000, CostUSD: 0.000125, Events: 1},
		},
		LastActivity: &latest,
	}
	got := newSummary("dev-123", "2026-12")
	got.add(events)
	got.roundTotals()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("resumo = %+v, esperado %+v", got, want)
	}
}

func TestSummarizeWithoutEvents(t *testing.T) {
	got := newSummary("dev-123", "2026-12")
	if got.TotalEvents != 0 || got.TotalCostUSD != 0 || got.LastActivity != nil {
		t.Errorf("resumo = %+v, esperado zerado", got)
	}
	if len(got.ByTool) != len(Tools) {
		t.Errorf("by_tool tem %d ferramentas, esperado %d", len(got.ByTool), len(Tools))
	}
}

func TestSummaryRoundsAfterLastPage(t *testing.T) {
	summary := newSummary("dev-123", "2026-12")
	page := []Event{{Tool: "bedrock", Quantity: 1, CostUSD: 0.0000004, Timestamp: testNow}}
	summary.add(page)
	summary.add(page)
	summary.roundTotals()
	if summary.TotalEvents != 2 || summary.TotalCostUSD != 0.000001 || summary.ByTool["bedrock"].CostUSD != 0.000001 {
		t.Errorf("resumo após duas páginas = %+v", summary)
	}
}
