package service

import "time"

// Tools lista as ferramentas aceitas, na ordem usada nas mensagens de erro.
var Tools = []string{"devin", "copilot", "bedrock"}

// Event é um evento de consumo já validado. Timestamp está sempre em UTC.
type Event struct {
	EventID     string
	DeveloperID string
	Tool        string
	Quantity    float64
	CostUSD     float64
	Timestamp   time.Time
}
