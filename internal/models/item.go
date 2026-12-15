package models

import "github.com/uptrace/bun"

// Item is one encrypted row of the library.
type Item struct {
	bun.BaseModel `bun:"table:items,alias:i"`

	Seq     int64  `bun:"seq,pk"`
	ID      string `bun:"id"`
	Deleted bool   `bun:"deleted"`
	Data    []byte `bun:"data"`

	// NULL when the row is not a photo, 0 pending, 1 done.
	AIFaces  *int64 `bun:"ai_faces"`
	AISearch *int64 `bun:"ai_search"`
	AILabels *int64 `bun:"ai_labels"`
}
