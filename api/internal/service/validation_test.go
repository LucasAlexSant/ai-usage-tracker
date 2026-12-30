package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

const validEvent = `{
	"event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
	"developer_id": "dev-123",
	"tool": "devin",
	"quantity": 12.5,
	"cost_usd": 28.13,
	"timestamp": "2026-12-15T10:30:00Z"
}`

// inputWith parte do evento válido e troca um campo. Valor vazio remove o campo.
func inputWith(t *testing.T, field, value string) EventInput {
	t.Helper()
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(validEvent), &fields); err != nil {
		t.Fatal(err)
	}
	if value == "" {
		delete(fields, field)
	} else {
		fields[field] = json.RawMessage(value)
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return parseInput(t, string(raw))
}

func parseInput(t *testing.T, raw string) EventInput {
	t.Helper()
	var input EventInput
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		t.Fatal(err)
	}
	return input
}

func TestParseEventValid(t *testing.T) {
	got, err := ParseEvent(parseInput(t, validEvent), testNow)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	want := Event{
		EventID:     "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
		DeveloperID: "dev-123",
		Tool:        "devin",
		Quantity:    12.5,
		CostUSD:     28.13,
		Timestamp:   time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC),
	}
	if got != want {
		t.Errorf("evento = %+v, esperado %+v", got, want)
	}
}

func TestParseEventFieldRules(t *testing.T) {
	tests := []struct {
		name, field, value string
		wantError          bool
	}{
		{"UUID ausente", "event_id", "", true},
		{"UUID nulo", "event_id", `null`, true},
		{"UUID malformado", "event_id", `"abc"`, true},
		{"UUID sem hifens", "event_id", `"8f14e45fceea4c6aa1b23d4e5f6a7b8c"`, true},
		{"developer só com espaços", "developer_id", `"   "`, true},
		{"developer numérico", "developer_id", `123`, true},
		{"identificador com 128 bytes", "developer_id", `"` + strings.Repeat("é", 64) + `"`, false},
		{"identificador com 129 bytes", "developer_id", `"` + strings.Repeat("é", 64) + `a"`, true},
		{"ferramenta desconhecida", "tool", `"chatgpt"`, true},
		{"ferramenta em maiúsculas", "tool", `"DEVIN"`, true},
		{"quantidade ausente", "quantity", "", true},
		{"quantidade zero", "quantity", `0`, true},
		{"quantidade negativa", "quantity", `-1`, true},
		{"quantidade em texto", "quantity", `"10"`, true},
		{"quantidade no limite", "quantity", `1e15`, false},
		{"quantidade absurda", "quantity", `1e200`, true},
		{"custo ausente", "cost_usd", "", true},
		{"custo negativo", "cost_usd", `-0.01`, true},
		{"custo zero é aceito", "cost_usd", `0`, false},
		{"custo no limite", "cost_usd", `1e15`, false},
		{"custo acima do limite", "cost_usd", `1000000000000001`, true},
		{"data ausente", "timestamp", "", true},
		{"data sem fuso", "timestamp", `"2026-12-15T10:30:00"`, true},
		{"dia inexistente", "timestamp", `"2026-02-30T10:30:00Z"`, true},
		{"data no futuro", "timestamp", `"2026-12-23T12:01:01Z"`, true},
		{"instante atual", "timestamp", `"2026-12-23T12:00:00Z"`, false},
		{"um nanossegundo no futuro", "timestamp", `"2026-12-23T12:00:00.000000001Z"`, true},
		// 23:00 do dia 23 em UTC+14 já passou quando são 12:00 UTC.
		{"fuso à frente mas já ocorrido", "timestamp", `"2026-12-23T23:00:00+14:00"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseEvent(inputWith(t, tt.field, tt.value), testNow)
			if !tt.wantError {
				if err != nil {
					t.Fatalf("erro inesperado: %v", err)
				}
				return
			}
			if got := errorFields(t, err); !slices.Equal(got, []string{tt.field}) {
				t.Errorf("campos com erro = %v, esperado só %q", got, tt.field)
			}
		})
	}
}

func TestParseEventReturnsAllErrors(t *testing.T) {
	input := parseInput(t, `{
		"event_id": "x", "developer_id": "", "tool": "x",
		"quantity": "muito", "cost_usd": -1, "timestamp": "ontem"
	}`)
	_, err := ParseEvent(input, testNow)

	want := []string{"event_id", "developer_id", "tool", "quantity", "cost_usd", "timestamp"}
	if got := errorFields(t, err); !slices.Equal(got, want) {
		t.Errorf("campos com erro = %v, esperado %v", got, want)
	}
}

func TestParseEventNormalizes(t *testing.T) {
	input := parseInput(t, `{
		"event_id": "8F14E45F-CEEA-4C6A-A1B2-3D4E5F6A7B8C", "developer_id": " dev-123 ",
		"tool": "copilot", "quantity": 1, "cost_usd": 0, "timestamp": "2026-11-30T22:00:00-03:00"
	}`)
	event, err := ParseEvent(input, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if event.EventID != "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c" {
		t.Errorf("event_id = %q, esperado em minúsculas", event.EventID)
	}
	if event.DeveloperID != "dev-123" {
		t.Errorf("developer_id = %q, esperado sem espaços nas pontas", event.DeveloperID)
	}
	// 22h de 30/11 em Brasília já é dezembro em UTC.
	if got := event.Timestamp.Format(time.RFC3339); got != "2026-12-01T01:00:00Z" {
		t.Errorf("timestamp = %s, esperado em UTC", got)
	}
}

func errorFields(t *testing.T, err error) []string {
	t.Helper()
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("erro = %v, esperado *ValidationError", err)
	}
	fields := make([]string, len(validation.Fields))
	for i, f := range validation.Fields {
		fields[i] = f.Field
	}
	return fields
}
