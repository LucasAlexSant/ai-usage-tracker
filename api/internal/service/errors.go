package service

import (
	"errors"
	"strings"
)

var (
	ErrDuplicateEvent    = errors.New("event_id já registrado")
	ErrDeveloperNotFound = errors.New("developer sem eventos registrados")
)

// FieldError descreve um problema em um campo da requisição.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError reúne todos os problemas encontrados em uma requisição.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Message
	}
	return strings.Join(parts, "; ")
}

func (e *ValidationError) add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// orNil evita devolver um *ValidationError vazio como se fosse um erro.
func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}
