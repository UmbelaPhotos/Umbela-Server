package models

import "github.com/uptrace/bun"

// PhotoVector is what the search compares a sentence against.
type PhotoVector struct {
	bun.BaseModel `bun:"table:photo_vectors,alias:pv"`

	PhotoID   string `bun:"photo_id,pk,type:text"`
	ModelHash string `bun:"model_hash,pk"`
	Vector    []byte `bun:"vector,nullzero"` // NULL when the photo could not be read
}
