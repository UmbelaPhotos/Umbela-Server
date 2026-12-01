package models

import (
	"time"

	"github.com/uptrace/bun"
)

type ModelType string

const (
	ModelFaceDetection  ModelType = "face_detection"
	ModelFaceEmbedding  ModelType = "face_embedding"
	ModelSearch         ModelType = "search"
	ModelDetection      ModelType = "detection"
	ModelClassification ModelType = "classification"
)

// AIModel is a model added by the user. The bundled ones are not stored. There
// is no bundled detection or classification model: all the added ones run.
type AIModel struct {
	bun.BaseModel `bun:"table:ai_models,alias:am"`

	ID            string    `bun:"id,pk,type:text"`
	Name          string    `bun:"name,notnull,unique"`
	Path          string    `bun:"model_path,notnull"`
	Hash          string    `bun:"hash,notnull"`            // SHA-256 of the file the user added
	TokenizerHash string    `bun:"tokenizer_hash,nullzero"` // only search models
	Type          ModelType `bun:"model_type,notnull,type:text"`
	IsDefault     bool      `bun:"is_default,notnull"`          // used instead of the bundled model
	Enabled       bool      `bun:"enabled,notnull"`             // detection and classification results are shown
	AlbumID       string    `bun:"album_id,type:text,nullzero"` // NULL = every photo
	Threshold     float64   `bun:"threshold,nullzero"`          // NULL = the default one
	CreatedAt     time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}
