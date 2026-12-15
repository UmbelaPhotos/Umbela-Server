package vault

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"umbela-server/internal/models"

	"github.com/uptrace/bun"
)

// Get returns the row of an id, deleted or not; nil when there is none.
func (v *Vault) Get(ctx context.Context, id string) (*models.Item, error) {
	return get(ctx, v.db, id)
}

func get(ctx context.Context, idb bun.IDB, id string) (*models.Item, error) {
	var item models.Item
	err := idb.NewSelect().Model(&item).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading item: %w", err)
	}
	return &item, nil
}

// Changes returns the rows written after since, oldest first, the highest seq
// there is, and whether rows were left out by the limit.
func (v *Vault) Changes(ctx context.Context, since int64, limit int) (items []models.Item, last int64, more bool, err error) {
	err = v.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := tx.NewSelect().Model((*models.Item)(nil)).
			ColumnExpr("COALESCE(MAX(seq), 0)").Scan(ctx, &last); err != nil {
			return err
		}
		return tx.NewSelect().Model(&items).Where("seq > ?", since).
			Order("seq").Limit(int64(limit) + 1).Scan(ctx)
	})
	if err != nil {
		return nil, 0, false, fmt.Errorf("reading changes: %w", err)
	}
	if len(items) > limit {
		items, more = items[:limit], true
	}
	return items, last, more, nil
}

// Op writes one row.
type Op struct {
	ID string
	// BaseSeq is the seq of the row being replaced; 0 when it must not exist,
	// or be deleted.
	BaseSeq int64
	Deleted bool
	Data    []byte
	IsPhoto bool
}

// Put writes every op, or none when one of them collides with the current rows.
// It returns the new seq of each op, or the rows that collided (seq 0 when the
// row does not exist).
func (v *Vault) Put(ctx context.Context, ops []Op) (applied, conflicts []models.Item, err error) {
	err = v.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		current := make([]*models.Item, len(ops))
		for i, op := range ops {
			row, err := get(ctx, tx, op.ID)
			if err != nil {
				return err
			}
			current[i] = row

			free := row == nil || row.Deleted
			switch {
			case op.BaseSeq == 0 && free:
			case op.BaseSeq != 0 && row != nil && row.Seq == op.BaseSeq:
			case row == nil:
				conflicts = append(conflicts, models.Item{ID: op.ID, Deleted: true})
			default:
				conflicts = append(conflicts, *row)
			}
		}
		if len(conflicts) > 0 {
			return nil
		}

		for i, op := range ops {
			item := models.Item{ID: op.ID, Deleted: op.Deleted}
			if !op.Deleted {
				item.Data = op.Data
				if op.IsPhoto {
					item.AIFaces, item.AISearch, item.AILabels = pending(current[i])
				}
			}
			// The old row goes away and the new one takes the next seq.
			result, err := tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO items (id, deleted, data, ai_faces, ai_search, ai_labels)
				 VALUES (?, ?, ?, ?, ?, ?)`,
				item.ID, item.Deleted, item.Data, item.AIFaces, item.AISearch, item.AILabels)
			if err != nil {
				return fmt.Errorf("writing item: %w", err)
			}
			if item.Seq, err = result.LastInsertId(); err != nil {
				return err
			}
			applied = append(applied, item)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return applied, conflicts, nil
}

// pending keeps what the models already did to the row being replaced.
func pending(old *models.Item) (faces, search, labels *int64) {
	if old != nil && old.AIFaces != nil {
		return old.AIFaces, old.AISearch, old.AILabels
	}
	return new(int64), new(int64), new(int64)
}
