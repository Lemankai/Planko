package models

import (
	"time"

	"github.com/google/uuid"
)

type Project struct {
	ID           uuid.UUID `db:"id" json:"id"`
	Name         string    `db:"name" json:"name"`
	Slug         string    `db:"slug" json:"slug"`
	Prefix       string    `db:"prefix" json:"prefix"`
	Description  string    `db:"description" json:"description"`
	Status       string    `db:"status" json:"status"`
	CRRoundLimit int       `db:"cr_round_limit" json:"cr_round_limit"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
}
