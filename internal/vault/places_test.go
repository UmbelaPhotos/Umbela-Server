package vault

import (
	"context"
	"testing"

	"umbela-server/internal/models"
)

func TestPlaceTimelineFiltersByCell(t *testing.T) {
	mk := func(id string, lat, lon float64) models.Photo {
		return models.Photo{ID: id, Hash: id, FilePath: "x", CapturedAt: 100, Latitude: lat, Longitude: lon}
	}
	v := seededVault(t, []models.Photo{
		mk("cdmx1", 19.4326, -99.1332),
		mk("cdmx2", 19.4400, -99.1400),
		mk("tokyo", 35.6762, 139.6503),
		mk("nyc", 40.7128, -74.0060),
		mk("nowhere", 0, 0),
	})
	ctx := context.Background()

	places, err := v.ListPlaces(ctx)
	if err != nil || len(places) != 3 {
		t.Fatalf("places = %d, %v", len(places), err)
	}
	ids := map[string][]string{}
	for _, p := range places {
		page, _, err := v.GetPlaceTimelinePage(ctx, []string{p.Id}, 0, 0, 0, "")
		if err != nil || len(page) != int(p.PhotoCount) {
			t.Fatalf("place %s: %d photos, want %d (%v)", p.Id, len(page), p.PhotoCount, err)
		}
		ids[p.Id] = nil
	}
	var all []string
	for id := range ids {
		all = append(all, id)
	}
	page, _, _ := v.GetPlaceTimelinePage(ctx, all, 0, 0, 0, "")
	if len(page) != 4 {
		t.Fatalf("all places = %d photos, want 4", len(page))
	}
}
