package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"ai-usage-tracker/api/internal/service"
)

// newTestRepository cria uma tabela temporária no LocalStack. Sem a variável
// TEST_DYNAMODB_ENDPOINT, os testes de integração são pulados.
func newTestRepository(t *testing.T) *DynamoDB {
	t.Helper()
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("defina TEST_DYNAMODB_ENDPOINT para rodar os testes de integração")
	}
	client := dynamodb.New(dynamodb.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(endpoint),
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
	})
	table := aws.String(fmt.Sprintf("test-%d", time.Now().UnixNano()))
	_, err := client.CreateTable(t.Context(), &dynamodb.CreateTableInput{
		TableName:   table,
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("sk"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("sk"), KeyType: types.KeyTypeRange},
		},
	})
	if err != nil {
		t.Fatalf("criar tabela: %v", err)
	}
	t.Cleanup(func() {
		// t.Context() já está cancelado durante o Cleanup.
		client.DeleteTable(context.Background(), &dynamodb.DeleteTableInput{TableName: table})
	})
	return NewDynamoDB(client, *table)
}

func event(id string, timestamp time.Time) service.Event {
	return service.Event{EventID: id, DeveloperID: "dev-1", Tool: "devin", Quantity: 1.5, CostUSD: 0.1, Timestamp: timestamp}
}

func ids(events []service.Event) string {
	var result string
	for _, e := range events {
		result += e.EventID + " "
	}
	return result
}

func TestOrderAndMonthBoundary(t *testing.T) {
	repo := newTestRepository(t)
	december := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, e := range []service.Event{
		event("inicio-dez", december),
		event("fim-nov", december.Add(-time.Nanosecond)),
		event("fracao", december.Add(500*time.Millisecond)),
		event("simultaneo", december),
		event("janeiro", december.AddDate(0, 1, 0)),
	} {
		if err := repo.Save(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}

	recent, err := repo.ListRecent(t.Context(), "dev-1", 4, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(recent), "janeiro fracao simultaneo inicio-dez "; got != want {
		t.Errorf("recentes = %q, esperado %q", got, want)
	}
	if want := event("fracao", december.Add(500*time.Millisecond)); recent[1] != want {
		t.Errorf("evento lido = %+v, esperado %+v", recent[1], want)
	}

	var month []service.Event
	err = repo.VisitMonth(t.Context(), "dev-1", "2026-12", func(page []service.Event) {
		month = append(month, page...)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(month), "inicio-dez simultaneo fracao "; got != want {
		t.Errorf("dezembro = %q, esperado %q", got, want)
	}
}

func TestDuplicateEventIsNotStoredTwice(t *testing.T) {
	repo := newTestRepository(t)
	first := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if err := repo.Save(t.Context(), event("repetido", first)); err != nil {
		t.Fatal(err)
	}
	// Outra data gera outra chave de ordenação: só o marcador detecta a repetição.
	if err := repo.Save(t.Context(), event("repetido", first.AddDate(0, 0, 1))); !errors.Is(err, service.ErrDuplicateEvent) {
		t.Errorf("erro = %v, esperado ErrDuplicateEvent", err)
	}
	events, err := repo.ListRecent(t.Context(), "dev-1", 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Errorf("%d eventos gravados, esperado 1", len(events))
	}
}

func TestHistoryResumesAfterLastDisplayedEvent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 10, 0, 0, 0, 7, time.UTC)
	svc := service.New(repo, time.Now)
	save := func(i int, timestamp time.Time) {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		if err := repo.Save(ctx, event(id, timestamp)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 4 {
		save(i, now)
	}
	first, err := svc.RecentEvents(ctx, "dev-1", 2, "")
	if err != nil || len(first.Items) != 2 || first.NextToken == "" {
		t.Fatalf("primeira página = %+v, erro = %v", first, err)
	}
	save(4, now.Add(time.Second))
	last, err := svc.RecentEvents(ctx, "dev-1", 2, first.NextToken)
	if err != nil || len(last.Items) != 2 || last.NextToken != "" {
		t.Fatalf("última página = %+v, erro = %v", last, err)
	}
	for i, e := range append(first.Items, last.Items...) {
		if e.EventID != fmt.Sprintf("00000000-0000-4000-8000-%012d", 3-i) {
			t.Fatalf("evento inesperado na posição %d: %s", i, e.EventID)
		}
	}
}

func TestConcurrentRetriesKeepOneEvent(t *testing.T) {
	repo := newTestRepository(t)
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := range 2 {
		// Chaves de ordenação diferentes para detectar uma dupla gravação.
		e := event("mesmo-id", time.Date(2026, 12, 10, 0, i, 0, 0, time.UTC))
		go func() {
			<-start
			results <- repo.Save(t.Context(), e)
		}()
	}
	close(start)
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("esperada uma única gravação bem-sucedida, erros: %v e %v", first, second)
	}
	events, err := repo.ListRecent(t.Context(), "dev-1", 2, nil)
	if err != nil || len(events) != 1 {
		t.Fatalf("histórico após reenvios concorrentes = %+v, erro: %v", events, err)
	}
}

// O DynamoDB devolve no máximo 1 MB por página. Cinco itens de 300 KB passam
// disso e obrigam a consulta a ler mais de uma.
func TestMonthReadsAllPages(t *testing.T) {
	repo := newTestRepository(t)
	const total = 5
	padding := fmt.Sprintf("%0300000d", 0)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range total {
		e := event(fmt.Sprintf("evento-%d", i), start.Add(time.Duration(i)*time.Minute))
		e.Tool = padding
		if err := repo.Save(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	var pages, count int
	err := repo.VisitMonth(t.Context(), "dev-1", "2026-12", func(page []service.Event) {
		pages++
		count += len(page)
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != total || pages < 2 {
		t.Errorf("%d eventos em %d páginas, esperado %d em várias páginas", count, pages, total)
	}
}
