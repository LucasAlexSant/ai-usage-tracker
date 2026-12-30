package service

import (
	"encoding/base64"
	"encoding/json"
	"time"
)

// Cursor identifica o último evento exibido, inclusive em caso de empate na data.
type Cursor struct {
	DeveloperID string    `json:"developer_id"`
	Timestamp   time.Time `json:"timestamp"`
	EventID     string    `json:"event_id"`
}

type EventPage struct {
	Items     []Event
	NextToken string
}

func (c Cursor) encode() (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeCursor(token, developerID string, errs *ValidationError) *Cursor {
	if token == "" {
		return nil
	}
	if len(token) <= 2048 {
		data, err := base64.RawURLEncoding.Strict().DecodeString(token)
		var c Cursor
		if err == nil && json.Unmarshal(data, &c) == nil && c.DeveloperID == developerID && uuidPattern.MatchString(c.EventID) {
			// Exige o formato emitido pela API, inclusive a presença da data.
			if canonical, err := c.encode(); err == nil && canonical == token {
				return &c
			}
		}
	}
	errs.add("next_token", "cursor inválido para esta pessoa")
	return nil
}
