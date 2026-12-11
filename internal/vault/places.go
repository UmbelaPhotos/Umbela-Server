package vault

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/models"
)

// placeOf returns the id and name of the place of some coordinates: a cell of
// a twentieth of a degree (about 5 km), so nearby photos share one marker.
func placeOf(lat, lon float64) (id, name string) {
	cellLat, cellLon := math.Round(lat*20)/20, math.Round(lon*20)/20
	return fmt.Sprintf("at_%.2f_%.2f", cellLat, cellLon), fmt.Sprintf("%.2f°, %.2f°", cellLat, cellLon)
}

const placeCellSize = 0.05

// placeCell is the centre of the cell a place id names.
func placeCell(id string) (lat, lon float64, ok bool) {
	parts := strings.Split(id, "_")
	if len(parts) != 3 || parts[0] != "at" {
		return 0, 0, false
	}
	lat, errLat := strconv.ParseFloat(parts[1], 64)
	lon, errLon := strconv.ParseFloat(parts[2], 64)
	return lat, lon, errLat == nil && errLon == nil
}

// groupPlaces groups photos, newest first, by place. The cover is the newest one
// and the places with more photos go first.
func groupPlaces(photos []models.Photo) []*pb.PlaceSummary {
	byID := map[string]*pb.PlaceSummary{}
	places := []*pb.PlaceSummary{}
	for i := range photos {
		p := &photos[i]
		id, name := placeOf(p.Latitude, p.Longitude)
		place := byID[id]
		if place == nil {
			place = &pb.PlaceSummary{Id: id, Name: name, CoverPhotoId: p.ID}
			byID[id] = place
			places = append(places, place)
		}
		// The marker goes in the middle of its photos.
		n := float64(place.PhotoCount)
		place.Latitude = (place.Latitude*n + p.Latitude) / (n + 1)
		place.Longitude = (place.Longitude*n + p.Longitude) / (n + 1)
		place.PhotoCount++
	}
	slices.SortStableFunc(places, func(a, b *pb.PlaceSummary) int {
		return cmp.Or(cmp.Compare(b.PhotoCount, a.PhotoCount), cmp.Compare(a.Name, b.Name))
	})
	return places
}

// ListPlaces returns the places where the photos were taken. The coordinates
// 0, 0 mean a photo has none.
func (v *Vault) ListPlaces(ctx context.Context) ([]*pb.PlaceSummary, error) {
	var photos []models.Photo
	err := v.db.NewSelect().Model(&photos).
		Where("deleted_at IS NULL").
		Where("(latitude <> 0 OR longitude <> 0)").
		Order("captured_at DESC", "id DESC").
		Scan(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return groupPlaces(photos), nil
}
