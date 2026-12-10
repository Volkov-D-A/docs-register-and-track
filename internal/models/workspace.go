package models

import (
	"time"

	"github.com/google/uuid"
)

// WorkspaceDocument is a bounded document preview under server-resolved read scopes.
type WorkspaceDocument struct {
	ID             uuid.UUID
	DocumentKind   string
	DocumentNumber string
	DocumentDate   time.Time
	RegisteredAt   time.Time
	Description    string
	Correspondents []string
}

type RegistrationDeskFilter struct {
	Pending  bool   `json:"pending"`
	MineOnly bool   `json:"mineOnly"`
	Search   string `json:"search"`
	Page     int    `json:"page"`
}

type RegistrationDeskRow struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Number  string `json:"number"`
	Date    string `json:"date"`
	Content string `json:"content"`
}

type RegistrationDeskPage struct {
	Items []RegistrationDeskRow `json:"items"`
	Total int                   `json:"total"`
	Today int                   `json:"today"`
}
