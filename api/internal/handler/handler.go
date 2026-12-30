// Package handler traduz HTTP para chamadas ao serviço e o resultado de volta
// para status e JSON.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"ai-usage-tracker/api/internal/service"
)

const (
	maxBodyBytes  = 1 << 20 // 1 MiB
	healthTimeout = 2 * time.Second
)

type Handler struct {
	service *service.Service
	logger  *slog.Logger
}

// New monta as rotas da API com o middleware de log.
func New(svc *service.Service, logger *slog.Logger) http.Handler {
	h := &Handler{service: svc, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /events", h.createEvent)
	mux.HandleFunc("GET /developers/{developer_id}/events", h.listEvents)
	mux.HandleFunc("GET /developers/{developer_id}/summary", h.getSummary)
	mux.HandleFunc("GET /health", h.health)
	return logRequests(logger, mux)
}

type eventResponse struct {
	EventID     string    `json:"event_id"`
	DeveloperID string    `json:"developer_id,omitempty"`
	Tool        string    `json:"tool"`
	Quantity    float64   `json:"quantity"`
	CostUSD     float64   `json:"cost_usd"`
	Timestamp   time.Time `json:"timestamp"`
}

type eventListResponse struct {
	Items     []eventResponse `json:"items"`
	NextToken string          `json:"next_token,omitempty"`
}

type errorResponse struct {
	Errors []service.FieldError `json:"errors"`
}

func (h *Handler) createEvent(w http.ResponseWriter, r *http.Request) {
	input, err := decodeEvent(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		message := "deve ser um objeto JSON válido"
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			message = "deve ter no máximo 1 MiB"
		}
		h.writeError(w, r, &service.ValidationError{Fields: []service.FieldError{{Field: "body", Message: message}}})
		return
	}

	event, err := h.service.RegisterEvent(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response := toEventResponse(event)
	response.DeveloperID = event.DeveloperID
	h.writeJSON(w, r, http.StatusCreated, response)
}

func decodeEvent(body io.Reader) (service.EventInput, error) {
	var input *service.EventInput
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(&input); err != nil {
		return service.EventInput{}, err
	}
	if input == nil {
		return service.EventInput{}, errors.New("objeto JSON nulo")
	}
	// Depois do objeto só pode vir o fim do corpo.
	if _, err := decoder.Token(); err == nil {
		return service.EventInput{}, errors.New("conteúdo extra depois do objeto JSON")
	} else if !errors.Is(err, io.EOF) {
		return service.EventInput{}, err
	}
	return *input, nil
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	limit := service.DefaultLimit
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		h.writeJSON(w, r, http.StatusBadRequest, singleError("query", "parâmetros malformados"))
		return
	}
	if raw := query.Get("limit"); raw != "" {
		// Um valor não numérico vira 0, que o serviço recusa como fora do intervalo.
		limit, _ = strconv.Atoi(raw)
	}

	page, err := h.service.RecentEvents(r.Context(), r.PathValue("developer_id"), limit, query.Get("next_token"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	items := make([]eventResponse, len(page.Items))
	for i, event := range page.Items {
		items[i] = toEventResponse(event)
	}
	h.writeJSON(w, r, http.StatusOK, eventListResponse{Items: items, NextToken: page.NextToken})
}

func (h *Handler) getSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.service.MonthlySummary(r.Context(), r.PathValue("developer_id"), r.URL.Query().Get("month"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, http.StatusOK, summary)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()

	if err := h.service.CheckHealth(ctx); err != nil {
		h.logger.ErrorContext(r.Context(), "DynamoDB indisponível", "request_id", requestID(r.Context()), "error", err)
		h.writeJSON(w, r, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	h.writeJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

// writeError é o único lugar que converte erros do serviço em status HTTP.
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *service.ValidationError
	switch {
	case errors.As(err, &validation):
		h.logger.InfoContext(r.Context(), "requisição inválida", "request_id", requestID(r.Context()), "error", err)
		h.writeJSON(w, r, http.StatusBadRequest, errorResponse{Errors: validation.Fields})
	case errors.Is(err, service.ErrDuplicateEvent):
		h.writeJSON(w, r, http.StatusConflict, singleError("event_id", "já foi registrado"))
	case errors.Is(err, service.ErrDeveloperNotFound):
		h.writeJSON(w, r, http.StatusNotFound, singleError("developer_id", "nenhum evento encontrado"))
	default:
		// O detalhe fica só no log; o cliente recebe uma mensagem genérica.
		h.logger.ErrorContext(r.Context(), "erro interno", "request_id", requestID(r.Context()), "error", err)
		h.writeJSON(w, r, http.StatusInternalServerError, singleError("internal", "erro interno, tente novamente"))
	}
}

func (h *Handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.logger.WarnContext(r.Context(), "falha ao enviar resposta", "request_id", requestID(r.Context()), "error", err)
	}
}

func singleError(field, message string) errorResponse {
	return errorResponse{Errors: []service.FieldError{{Field: field, Message: message}}}
}

func toEventResponse(event service.Event) eventResponse {
	return eventResponse{
		EventID:   event.EventID,
		Tool:      event.Tool,
		Quantity:  event.Quantity,
		CostUSD:   event.CostUSD,
		Timestamp: event.Timestamp,
	}
}
