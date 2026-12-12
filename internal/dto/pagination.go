package dto

import (
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
)

const (
	DefaultPageLimit = 20
	MaxPageLimit     = 100
)

type PageRequest struct {
	Limit  int
	Cursor string
}

func (p PageRequest) NormalizedLimit() int {
	switch {
	case p.Limit <= 0:
		return DefaultPageLimit
	case p.Limit > MaxPageLimit:
		return MaxPageLimit
	default:
		return p.Limit
	}
}

func (p PageRequest) DecodeCursor() (pagination.Cursor, bool, error) {
	return pagination.Decode(p.Cursor)
}

type CursorPage[T any] struct {
	Data       T      `json:"data"`
	NextCursor string `json:"next_cursor"`
}

func PageFrom[T any](data T, hasMore bool, lastCreatedAt time.Time, lastID int64) CursorPage[T] {
	page := CursorPage[T]{Data: data}
	if hasMore {
		page.NextCursor = pagination.Encode(pagination.Cursor{CreatedAt: lastCreatedAt, ID: lastID})
	}
	return page
}
