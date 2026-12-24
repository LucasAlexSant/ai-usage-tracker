package service

import (
	"math"
	"time"
)

// ToolUsage é o consumo de uma ferramenta. A unidade de Quantity depende da
// ferramenta, por isso as quantidades nunca são somadas entre ferramentas.
type ToolUsage struct {
	Quantity float64 `json:"quantity"`
	CostUSD  float64 `json:"cost_usd"`
	Events   int     `json:"events"`
}

// Summary é o consumo de uma pessoa em um mês. LastActivity é nil quando não
// houve consumo no mês.
type Summary struct {
	DeveloperID  string               `json:"developer_id"`
	Month        string               `json:"month"`
	TotalCostUSD float64              `json:"total_cost_usd"`
	TotalEvents  int                  `json:"total_events"`
	ByTool       map[string]ToolUsage `json:"by_tool"`
	LastActivity *time.Time           `json:"last_activity"`
}

// Summarize calcula o resumo a partir dos eventos do mês, em qualquer ordem.
func Summarize(developerID, month string, events []Event) Summary {
	summary := Summary{
		DeveloperID: developerID,
		Month:       month,
		TotalEvents: len(events),
		ByTool:      make(map[string]ToolUsage, len(Tools)),
	}
	// Todas as ferramentas aparecem na resposta, mesmo sem consumo.
	for _, tool := range Tools {
		summary.ByTool[tool] = ToolUsage{}
	}

	for _, event := range events {
		summary.TotalCostUSD += event.CostUSD

		usage := summary.ByTool[event.Tool]
		usage.Quantity += event.Quantity
		usage.CostUSD += event.CostUSD
		usage.Events++
		summary.ByTool[event.Tool] = usage

		if summary.LastActivity == nil || event.Timestamp.After(*summary.LastActivity) {
			timestamp := event.Timestamp
			summary.LastActivity = &timestamp
		}
	}

	summary.TotalCostUSD = round(summary.TotalCostUSD)
	for tool, usage := range summary.ByTool {
		usage.Quantity = round(usage.Quantity)
		usage.CostUSD = round(usage.CostUSD)
		summary.ByTool[tool] = usage
	}
	return summary
}

// round elimina o ruído da soma em ponto flutuante (0.1 + 0.2 = 0.30000000000000004).
// Seis casas preservam custos menores que um centavo, comuns em tokens.
func round(value float64) float64 {
	const scale = 1e6
	return math.Round(value*scale) / scale
}
