package service

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100

	maxDeveloperIDLength = 128
	// maxNumber fica longe de qualquer consumo real e dentro do que o DynamoDB aceita.
	maxNumber = 1e15
	// clockTolerance absorve pequenas diferenças entre o relógio do cliente e o da API.
	clockTolerance = time.Minute

	monthLayout = "2006-01"
	msgRequired = "é obrigatório"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// EventInput guarda cada campo ainda em JSON bruto. Assim um tipo errado em um
// campo vira um erro daquele campo e não impede a validação dos demais.
type EventInput struct {
	EventID     json.RawMessage `json:"event_id"`
	DeveloperID json.RawMessage `json:"developer_id"`
	Tool        json.RawMessage `json:"tool"`
	Quantity    json.RawMessage `json:"quantity"`
	CostUSD     json.RawMessage `json:"cost_usd"`
	Timestamp   json.RawMessage `json:"timestamp"`
}

// ParseEvent valida todos os campos e devolve o evento normalizado ou um
// *ValidationError com todos os problemas encontrados.
func ParseEvent(in EventInput, now time.Time) (Event, error) {
	var event Event
	errs := &ValidationError{}

	if id, ok := parseField[string](in.EventID, "event_id", "um texto", errs); ok {
		if !uuidPattern.MatchString(id) {
			errs.add("event_id", "deve ser um UUID válido")
		}
		event.EventID = strings.ToLower(id)
	}

	if id, ok := parseField[string](in.DeveloperID, "developer_id", "um texto", errs); ok {
		event.DeveloperID = checkDeveloperID(id, errs)
	}

	if tool, ok := parseField[string](in.Tool, "tool", "um texto", errs); ok {
		if !slices.Contains(Tools, tool) {
			errs.add("tool", "deve ser um de: "+strings.Join(Tools, ", "))
		}
		event.Tool = tool
	}

	if quantity, ok := parseField[float64](in.Quantity, "quantity", "um número", errs); ok {
		if quantity <= 0 {
			errs.add("quantity", "deve ser maior que 0")
		} else if quantity > maxNumber {
			errs.add("quantity", "está acima do valor máximo permitido")
		}
		event.Quantity = quantity
	}

	if cost, ok := parseField[float64](in.CostUSD, "cost_usd", "um número", errs); ok {
		if cost < 0 {
			errs.add("cost_usd", "deve ser maior ou igual a 0")
		} else if cost > maxNumber {
			errs.add("cost_usd", "está acima do valor máximo permitido")
		}
		event.CostUSD = cost
	}

	if raw, ok := parseField[string](in.Timestamp, "timestamp", "um texto", errs); ok {
		timestamp, err := time.Parse(time.RFC3339, raw)
		timestamp = timestamp.UTC()
		if err != nil || timestamp.Year() < 1 {
			errs.add("timestamp", "deve estar no formato ISO-8601 com fuso, ex.: 2026-12-15T10:30:00Z")
		} else if timestamp.After(now.Add(clockTolerance)) {
			errs.add("timestamp", "não pode estar no futuro")
		}
		event.Timestamp = timestamp
	}

	if err := errs.orNil(); err != nil {
		return Event{}, err
	}
	return event, nil
}

// parseField converte um campo obrigatório. Se ele estiver ausente ou tiver o
// tipo errado, registra o erro e devolve ok=false.
func parseField[T any](raw json.RawMessage, field, typeName string, errs *ValidationError) (value T, ok bool) {
	if len(raw) == 0 || string(raw) == "null" {
		errs.add(field, msgRequired)
		return value, false
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		errs.add(field, "deve ser "+typeName)
		return value, false
	}
	return value, true
}

func checkDeveloperID(raw string, errs *ValidationError) string {
	id := strings.TrimSpace(raw)
	if id == "" {
		errs.add("developer_id", "não pode ser vazio")
	} else if len(id) > maxDeveloperIDLength {
		errs.add("developer_id", fmt.Sprintf("deve ter no máximo %d bytes", maxDeveloperIDLength))
	}
	return id
}
