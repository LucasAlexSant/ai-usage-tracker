package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-usage-tracker/api/internal/service"
)

// fakeRepository guarda os eventos em memória para testar a API sem DynamoDB.
type fakeRepository struct {
	events []service.Event
	err    error
}

func (f *fakeRepository) Save(_ context.Context, event service.Event) error {
	if f.err != nil {
		return f.err
	}
	for _, saved := range f.events {
		if saved.EventID == event.EventID {
			return service.ErrDuplicateEvent
		}
	}
	f.events = append(f.events, event)
	return nil
}

func (f *fakeRepository) ListRecent(_ context.Context, developerID string, limit int, after *service.Cursor) ([]service.Event, error) {
	events := f.filter(developerID, "")
	slices.SortFunc(events, func(a, b service.Event) int {
		if a.Timestamp.Equal(b.Timestamp) {
			return strings.Compare(b.EventID, a.EventID)
		}
		return b.Timestamp.Compare(a.Timestamp)
	})
	if after != nil {
		events = slices.DeleteFunc(events, func(e service.Event) bool {
			return e.Timestamp.After(after.Timestamp) || e.Timestamp.Equal(after.Timestamp) && e.EventID >= after.EventID
		})
	}
	return events[:min(limit, len(events))], f.err
}

func (f *fakeRepository) VisitMonth(_ context.Context, developerID, month string, visit func([]service.Event)) error {
	visit(f.filter(developerID, month))
	return f.err
}

func (f *fakeRepository) Ping(context.Context) error { return f.err }

func (f *fakeRepository) filter(developerID, month string) []service.Event {
	var found []service.Event
	for _, event := range f.events {
		if event.DeveloperID == developerID && strings.HasPrefix(event.Timestamp.Format(time.RFC3339), month) {
			found = append(found, event)
		}
	}
	return found
}

func newAPI(repo *fakeRepository) http.Handler {
	now := func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }
	return New(service.New(repo, now), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func send(api http.Handler, method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	api.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
	return recorder
}

func eventBody(id, timestamp string) string {
	return `{"event_id":"` + id + `","developer_id":"dev-123","tool":"copilot","quantity":10,"cost_usd":2.5,"timestamp":"` + timestamp + `"}`
}

const (
	idA = "00000000-0000-4000-8000-00000000000a"
	idB = "00000000-0000-4000-8000-00000000000b"
	idC = "00000000-0000-4000-8000-00000000000c"
)

func TestCreateEventThenReadIt(t *testing.T) {
	api := newAPI(&fakeRepository{})

	for id, timestamp := range map[string]string{
		idA: "2026-11-20T10:00:00Z",
		idB: "2026-12-10T10:00:00Z",
		idC: "2026-12-20T10:00:00Z",
	} {
		if got := send(api, "POST", "/events", eventBody(id, timestamp)); got.Code != http.StatusCreated {
			t.Fatalf("POST = %d %s, esperado 201", got.Code, got.Body)
		}
	}

	var list eventListResponse
	decode(t, send(api, "GET", "/developers/dev-123/events?limit=2", ""), http.StatusOK, &list)
	if len(list.Items) != 2 || list.Items[0].EventID != idC || list.Items[1].EventID != idB {
		t.Errorf("lista = %+v, esperado os 2 mais recentes em ordem decrescente", list.Items)
	}

	// Sem month, usa o mês corrente do relógio de teste: dezembro.
	var summary service.Summary
	decode(t, send(api, "GET", "/developers/dev-123/summary", ""), http.StatusOK, &summary)
	if summary.Month != "2026-12" || summary.TotalEvents != 2 || summary.TotalCostUSD != 5 {
		t.Errorf("resumo = %+v, esperado 2 eventos e US$ 5 em 2026-12", summary)
	}
}

func TestHistoryCursor(t *testing.T) {
	api := newAPI(&fakeRepository{})
	for _, id := range []string{idA, idB, idC} {
		decode(t, send(api, "POST", "/events", eventBody(id, "2026-12-01T00:00:00Z")), 201, &eventResponse{})
	}
	const path = "/developers/dev-123/events?limit=2"
	var first, last eventListResponse
	decode(t, send(api, "GET", path, ""), 200, &first)
	if len(first.Items) != 2 || first.Items[1].EventID != idB || first.NextToken == "" {
		t.Fatalf("primeira página = %+v", first)
	}
	decode(t, send(api, "GET", path+"&next_token="+first.NextToken, ""), 200, &last)
	if len(last.Items) != 1 || last.Items[0].EventID != idA || last.NextToken != "" {
		t.Fatalf("última página = %+v", last)
	}
	for _, token := range []string{first.NextToken, "!!!", "e30", strings.Repeat("a", 2049)} {
		var got errorResponse
		decode(t, send(api, "GET", "/developers/other/events?next_token="+token, ""), 400, &got)
		if len(got.Errors) != 1 || got.Errors[0].Field != "next_token" {
			t.Fatalf("erro de cursor = %+v", got)
		}
	}
}

func TestCreateEventInvalid(t *testing.T) {
	repo := &fakeRepository{}
	body := `{"event_id":"` + idA + `","developer_id":"dev-123","tool":"x","quantity":0,"cost_usd":1,"timestamp":"2026-12-10T10:00:00Z"}`

	var got errorResponse
	decode(t, send(newAPI(repo), "POST", "/events", body), http.StatusBadRequest, &got)

	want := []service.FieldError{
		{Field: "tool", Message: "deve ser um de: devin, copilot, bedrock"},
		{Field: "quantity", Message: "deve ser maior que 0"},
	}
	if !reflect.DeepEqual(got.Errors, want) {
		t.Errorf("erros = %+v, esperado %+v", got.Errors, want)
	}
	if len(repo.events) != 0 {
		t.Error("evento inválido foi gravado")
	}
}

func TestSummaryOnlyUsesTheRequestedDeveloper(t *testing.T) {
	api := newAPI(&fakeRepository{})
	body := eventBody(idA, "2026-12-01T01:00:00Z")
	other := strings.NewReplacer(idA, idB, "dev-123", "dev-1234").Replace(body)
	for _, raw := range []string{body, other} {
		decode(t, send(api, "POST", "/events", raw), http.StatusCreated, &eventResponse{})
	}
	var summary service.Summary
	decode(t, send(api, "GET", "/developers/dev-123/summary", ""), http.StatusOK, &summary)
	if summary.TotalEvents != 1 || summary.TotalCostUSD != 2.5 {
		t.Errorf("resumo inclui consumo de outra pessoa: %+v", summary)
	}
}

func TestCreateEventDuplicate(t *testing.T) {
	repo := &fakeRepository{}
	api := newAPI(repo)
	send(api, "POST", "/events", eventBody(idA, "2026-12-10T10:00:00Z"))

	if got := send(api, "POST", "/events", eventBody(idA, "2026-12-11T10:00:00Z")); got.Code != http.StatusConflict {
		t.Errorf("status = %d, esperado 409", got.Code)
	}
}

func TestBodySizeLimit(t *testing.T) {
	body := eventBody(idA, "2026-12-10T10:00:00Z")
	body += strings.Repeat(" ", maxBodyBytes-len(body))
	api := newAPI(&fakeRepository{})
	var got errorResponse
	decode(t, send(api, "POST", "/events", body+" "), http.StatusBadRequest, &got)
	if len(got.Errors) != 1 || got.Errors[0].Field != "body" || !strings.Contains(got.Errors[0].Message, "1 MiB") {
		t.Errorf("erro de tamanho = %+v", got.Errors)
	}
	decode(t, send(api, "POST", "/events", body), http.StatusCreated, &eventResponse{})
}

func TestNullIsNotAnEventObject(t *testing.T) {
	var got errorResponse
	decode(t, send(newAPI(&fakeRepository{}), "POST", "/events", "null"), http.StatusBadRequest, &got)
	if len(got.Errors) != 1 || got.Errors[0].Field != "body" {
		t.Errorf("esperado erro no corpo, recebido %+v", got.Errors)
	}
}

func TestStatusCodes(t *testing.T) {
	saved := service.Event{EventID: idA, DeveloperID: "dev-123", Tool: "devin", Quantity: 1, Timestamp: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"JSON malformado", "POST", "/events", `{`, 400},
		{"corpo vazio", "POST", "/events", ``, 400},
		{"corpo não é objeto", "POST", "/events", `[]`, 400},
		{"dois objetos no corpo", "POST", "/events", `{} {}`, 400},
		{"limit no máximo", "GET", "/developers/dev-123/events?limit=100", "", 200},
		{"limit acima do máximo", "GET", "/developers/dev-123/events?limit=101", "", 400},
		{"limit zero", "GET", "/developers/dev-123/events?limit=0", "", 400},
		{"escape inválido", "GET", "/developers/dev-123/events?next_token=%ZZ", "", 400},
		{"limit não numérico", "GET", "/developers/dev-123/events?limit=abc", "", 400},
		{"month inválido", "GET", "/developers/dev-123/summary?month=abc", "", 400},
		{"mês inexistente", "GET", "/developers/dev-123/summary?month=2026-13", "", 400},
		{"mês sem consumo de quem tem histórico", "GET", "/developers/dev-123/summary?month=2026-12", "", 200},
		{"resumo de pessoa desconhecida", "GET", "/developers/ninguem/summary", "", 404},
		{"eventos de pessoa desconhecida", "GET", "/developers/ninguem/events", "", 404},
		{"saúde", "GET", "/health", "", 200},
		{"método errado", "GET", "/events", "", 405},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newAPI(&fakeRepository{events: []service.Event{saved}})
			if got := send(api, tt.method, tt.path, tt.body); got.Code != tt.want {
				t.Errorf("status = %d, esperado %d; corpo: %s", got.Code, tt.want, got.Body)
			}
		})
	}
}

func TestDatabaseFailure(t *testing.T) {
	api := newAPI(&fakeRepository{err: errors.New("segredo: conexão recusada")})

	got := send(api, "POST", "/events", eventBody(idA, "2026-12-10T10:00:00Z"))
	if got.Code != http.StatusInternalServerError {
		t.Errorf("POST = %d, esperado 500", got.Code)
	}
	if strings.Contains(got.Body.String(), "segredo") {
		t.Error("a resposta expõe o erro interno")
	}
	if got := send(api, "GET", "/health", ""); got.Code != http.StatusServiceUnavailable {
		t.Errorf("health = %d, esperado 503", got.Code)
	}
}

func TestRequestIDLinksResponseToLog(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	api := New(service.New(&fakeRepository{}, time.Now), logger)
	resp := send(api, "GET", "/developers/desconhecido/events", "")
	var entry struct {
		RequestID string `json:"request_id"`
		Status    int    `json:"status"`
	}
	if err := json.Unmarshal([]byte(logs.String()), &entry); err != nil {
		t.Fatal(err)
	}
	if id := resp.Header().Get("X-Request-ID"); id == "" || entry.RequestID != id || entry.Status != http.StatusNotFound {
		t.Errorf("X-Request-ID = %q, log = %+v", id, entry)
	}
}

func TestFailedPageDiscardsPartialSummary(t *testing.T) {
	// O repositório entrega uma página e falha ao buscar a próxima.
	api := newAPI(&fakeRepository{
		events: []service.Event{{DeveloperID: "dev-123", Tool: "bedrock", CostUSD: 10, Timestamp: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}},
		err:    errors.New("segunda página indisponível"),
	})
	var got errorResponse
	decode(t, send(api, "GET", "/developers/dev-123/summary?month=2026-12", ""), http.StatusInternalServerError, &got)
	if len(got.Errors) != 1 || got.Errors[0].Field != "internal" {
		t.Errorf("erro de leitura = %+v", got.Errors)
	}
}

func decode(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, target any) {
	t.Helper()
	if response.Code != wantStatus {
		t.Fatalf("status = %d, esperado %d; corpo: %s", response.Code, wantStatus, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatal(err)
	}
}
