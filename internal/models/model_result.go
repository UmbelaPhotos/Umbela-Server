package models

import "github.com/uptrace/bun"

// ModelRun marks a photo as processed by a model, even if nothing was found.
type ModelRun struct {
	bun.BaseModel `bun:"table:model_runs,alias:mr"`

	PhotoID   string `bun:"photo_id,pk,type:text"`
	ModelHash string `bun:"model_hash,pk"`
	RanAt     int64  `bun:"ran_at,notnull"`
}

// PhotoDetection is an object found in a photo.
type PhotoDetection struct {
	bun.BaseModel `bun:"table:photo_detections,alias:pd"`

	PhotoID   string `bun:"photo_id,pk,type:text"`
	ModelHash string `bun:"model_hash,pk"`
	Number    int    `bun:"number,pk"` // position among the detections of the photo
	Label     string `bun:"label,notnull"`

	// The box is relative to the photo, like the one of PhotoFace.
	BBoxMinX float64 `bun:"bbox_min_x,notnull"`
	BBoxMinY float64 `bun:"bbox_min_y,notnull"`
	BBoxMaxX float64 `bun:"bbox_max_x,notnull"`
	BBoxMaxY float64 `bun:"bbox_max_y,notnull"`

	Confidence float64 `bun:"confidence"`
}

// PhotoClassification is a class given to a whole photo.
type PhotoClassification struct {
	bun.BaseModel `bun:"table:photo_classifications,alias:pc"`

	PhotoID    string  `bun:"photo_id,pk,type:text"`
	ModelHash  string  `bun:"model_hash,pk"`
	ClassID    int     `bun:"class_id,pk"`
	Label      string  `bun:"label,notnull"` // two classes may share a label
	Confidence float64 `bun:"confidence"`
}
