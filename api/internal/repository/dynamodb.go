// Package repository grava e consulta eventos no DynamoDB.
//
// A tabela tem dois tipos de item:
//
//	evento:   pk = DEV#<developer_id>   sk = <timestamp UTC>#<event_id>
//	marcador: pk = EVENT#<event_id>     sk = EVENT
//
// O evento atende às consultas por pessoa e por mês. O marcador garante que um
// event_id seja gravado uma única vez, mesmo reenviado com outra data.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"ai-usage-tracker/api/internal/service"
)

const (
	developerPrefix = "DEV#"
	eventPrefix     = "EVENT#"
	markerSortKey   = "EVENT"

	// sortKeyLayout tem tamanho fixo para que a ordem alfabética da chave seja
	// igual à ordem cronológica. RFC3339Nano não serve: ele corta zeros finais.
	sortKeyLayout = "2006-01-02T15:04:05.000000000Z"
)

type DynamoDB struct {
	client *dynamodb.Client
	table  string
}

func NewDynamoDB(client *dynamodb.Client, table string) *DynamoDB {
	return &DynamoDB{client: client, table: table}
}

type eventItem struct {
	PK          string  `dynamodbav:"pk"`
	SK          string  `dynamodbav:"sk"`
	EventID     string  `dynamodbav:"event_id"`
	DeveloperID string  `dynamodbav:"developer_id"`
	Tool        string  `dynamodbav:"tool"`
	Quantity    float64 `dynamodbav:"quantity"`
	CostUSD     float64 `dynamodbav:"cost_usd"`
	Timestamp   string  `dynamodbav:"timestamp"`
}

// Save grava marcador e evento na mesma transação: ou entram os dois, ou nenhum.
func (r *DynamoDB) Save(ctx context.Context, event service.Event) error {
	timestamp := event.Timestamp.UTC().Format(sortKeyLayout)
	item, err := attributevalue.MarshalMap(eventItem{
		PK:          developerPrefix + event.DeveloperID,
		SK:          timestamp + "#" + event.EventID,
		EventID:     event.EventID,
		DeveloperID: event.DeveloperID,
		Tool:        event.Tool,
		Quantity:    event.Quantity,
		CostUSD:     event.CostUSD,
		Timestamp:   timestamp,
	})
	if err != nil {
		return fmt.Errorf("converter evento: %w", err)
	}

	_, err = r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName: &r.table,
				Item: map[string]types.AttributeValue{
					"pk": stringValue(eventPrefix + event.EventID),
					"sk": stringValue(markerSortKey),
				},
				ConditionExpression: aws.String("attribute_not_exists(pk)"),
			}},
			{Put: &types.Put{TableName: &r.table, Item: item}},
		},
	})
	if isConditionFailure(err) {
		return service.ErrDuplicateEvent
	}
	return err
}

// isConditionFailure indica se a transação foi cancelada porque o marcador já existia.
func isConditionFailure(err error) bool {
	var canceled *types.TransactionCanceledException
	if !errors.As(err, &canceled) {
		return false
	}
	for _, reason := range canceled.CancellationReasons {
		if aws.ToString(reason.Code) == "ConditionalCheckFailed" {
			return true
		}
	}
	return false
}

func (r *DynamoDB) ListRecent(ctx context.Context, developerID string, limit int, after *service.Cursor) ([]service.Event, error) {
	pk := stringValue(developerPrefix + developerID)
	query := &dynamodb.QueryInput{
		TableName:              &r.table,
		KeyConditionExpression: aws.String("pk = :pk"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk": pk,
		},
		ScanIndexForward: aws.Bool(false),
		Limit:            aws.Int32(int32(limit)),
	}
	if after != nil {
		query.ExclusiveStartKey = map[string]types.AttributeValue{
			"pk": pk,
			"sk": stringValue(after.Timestamp.UTC().Format(sortKeyLayout) + "#" + after.EventID),
		}
	}
	output, err := r.client.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return toEvents(output.Items)
}

// VisitMonth processa cada página antes de buscar a próxima.
func (r *DynamoDB) VisitMonth(ctx context.Context, developerID, month string, visit func([]service.Event)) error {
	paginator := dynamodb.NewQueryPaginator(r.client, &dynamodb.QueryInput{
		TableName:              &r.table,
		KeyConditionExpression: aws.String("pk = :pk AND begins_with(sk, :month)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":pk":    stringValue(developerPrefix + developerID),
			":month": stringValue(month + "-"),
		},
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}
		pageEvents, err := toEvents(page.Items)
		if err != nil {
			return err
		}
		visit(pageEvents)
	}
	return nil
}

// Ping confirma que o DynamoDB responde e que a tabela existe.
func (r *DynamoDB) Ping(ctx context.Context) error {
	_, err := r.client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: &r.table})
	return err
}

func toEvents(rows []map[string]types.AttributeValue) ([]service.Event, error) {
	events := make([]service.Event, 0, len(rows))
	for _, row := range rows {
		var item eventItem
		if err := attributevalue.UnmarshalMap(row, &item); err != nil {
			return nil, fmt.Errorf("ler evento: %w", err)
		}
		timestamp, err := time.Parse(sortKeyLayout, item.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("ler data do evento %s: %w", item.EventID, err)
		}
		events = append(events, service.Event{
			EventID:     item.EventID,
			DeveloperID: item.DeveloperID,
			Tool:        item.Tool,
			Quantity:    item.Quantity,
			CostUSD:     item.CostUSD,
			Timestamp:   timestamp,
		})
	}
	return events, nil
}

func stringValue(value string) types.AttributeValue {
	return &types.AttributeValueMemberS{Value: value}
}
