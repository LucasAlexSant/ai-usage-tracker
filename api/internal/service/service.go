// Package service contém as regras de negócio: validação dos eventos e cálculo
// do resumo mensal. Não conhece HTTP nem DynamoDB.
package service

import (
	"context"
	"fmt"
	"time"
)

// Repository é o que o serviço precisa do armazenamento.
type Repository interface {
	// Save grava o evento ou devolve ErrDuplicateEvent se o event_id já existir.
	Save(ctx context.Context, event Event) error
	// ListRecent devolve até limit eventos, do mais recente para o mais antigo.
	ListRecent(ctx context.Context, developerID string, limit int, after *Cursor) ([]Event, error)
	// VisitMonth entrega uma página por vez, em sequência, para o mês em UTC.
	VisitMonth(ctx context.Context, developerID, month string, visit func([]Event)) error
	Ping(ctx context.Context) error
}

type Service struct {
	repo Repository
	now  func() time.Time
}

// New recebe o relógio como parâmetro para que os testes controlem a data atual.
func New(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

func (s *Service) RegisterEvent(ctx context.Context, in EventInput) (Event, error) {
	event, err := ParseEvent(in, s.now())
	if err != nil {
		return Event{}, err
	}
	if err := s.repo.Save(ctx, event); err != nil {
		return Event{}, fmt.Errorf("gravar evento %s: %w", event.EventID, err)
	}
	return event, nil
}

func (s *Service) RecentEvents(ctx context.Context, developerID string, limit int, token string) (EventPage, error) {
	errs := &ValidationError{}
	developerID = checkDeveloperID(developerID, errs)
	if limit < 1 || limit > MaxLimit {
		errs.add("limit", fmt.Sprintf("deve ser um número inteiro entre 1 e %d", MaxLimit))
	}
	after := decodeCursor(token, developerID, errs)
	if err := errs.orNil(); err != nil {
		return EventPage{}, err
	}

	// Um item extra evita oferecer outra página quando a última está cheia.
	events, err := s.repo.ListRecent(ctx, developerID, limit+1, after)
	if err != nil {
		return EventPage{}, fmt.Errorf("listar eventos: %w", err)
	}
	if len(events) == 0 && after == nil {
		return EventPage{}, ErrDeveloperNotFound
	}
	page := EventPage{Items: events}
	if len(events) > limit {
		page.Items = events[:limit]
		last := events[limit-1]
		page.NextToken, err = (Cursor{developerID, last.Timestamp, last.EventID}).encode()
	}
	return page, err
}

// MonthlySummary usa o mês corrente em UTC quando month é vazio. Quem tem
// histórico mas não consumiu no mês recebe um resumo zerado; quem nunca
// registrou eventos recebe ErrDeveloperNotFound.
func (s *Service) MonthlySummary(ctx context.Context, developerID, month string) (Summary, error) {
	errs := &ValidationError{}
	developerID = checkDeveloperID(developerID, errs)
	if month == "" {
		month = s.now().UTC().Format(monthLayout)
	} else if _, err := time.Parse(monthLayout, month); err != nil {
		errs.add("month", "deve estar no formato AAAA-MM, ex.: 2026-12")
	}
	if err := errs.orNil(); err != nil {
		return Summary{}, err
	}

	summary := newSummary(developerID, month)
	if err := s.repo.VisitMonth(ctx, developerID, month, summary.add); err != nil {
		return Summary{}, fmt.Errorf("listar eventos do mês: %w", err)
	}
	if summary.TotalEvents == 0 {
		history, err := s.repo.ListRecent(ctx, developerID, 1, nil)
		if err != nil {
			return Summary{}, fmt.Errorf("verificar histórico: %w", err)
		}
		if len(history) == 0 {
			return Summary{}, ErrDeveloperNotFound
		}
	}
	summary.roundTotals()
	return summary, nil
}

func (s *Service) CheckHealth(ctx context.Context) error {
	return s.repo.Ping(ctx)
}
