//go:build ai

package vault

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/storage"

	"github.com/uptrace/bun"
)

const (
	defaultSearchLimit = 100
	maxSearchLimit     = 500
	maxSearchLength    = 500
)

// SearchPhotos returns the photos that best match the sentence, best first,
// among those where every one of the people appears.
func (v *Vault) SearchPhotos(ctx context.Context, query string, personIDs []string, limit int) ([]*pb.SearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > maxSearchLength {
		return nil, ErrInvalidSearch
	}
	if limit <= 0 {
		limit = defaultSearchLimit
	}

	engine, err := v.searchEngine(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSearchUnavailable, err)
	}
	found, err := search.Find(ctx, engine, storage.NewSearchRepository(v.db), query, personIDs, min(limit, maxSearchLimit))
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}

	ids := make([]string, len(found))
	for i, h := range found {
		ids[i] = h.PhotoID
	}
	var photos []*models.Photo
	if err := v.db.NewSelect().Model(&photos).Where("id IN (?)", bun.In(ids)).Where("deleted_at IS NULL").Scan(ctx); err != nil {
		return nil, fmt.Errorf("reading found photos: %w", err)
	}
	byID := make(map[string]*models.Photo, len(photos))
	for _, p := range photos {
		byID[p.ID] = p
	}

	hits := make([]*pb.SearchHit, 0, len(found))
	for _, h := range found {
		if p := byID[h.PhotoID]; p != nil {
			hits = append(hits, &pb.SearchHit{Photo: photoSummary(p), Score: h.Score})
		}
	}
	return hits, nil
}
