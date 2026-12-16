package vault

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/crypto"
)

// takeoutMetadata has the fields add reads from a Google Takeout JSON, and the
// ones Google does not have.
type takeoutMetadata struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	PhotoTakenTime struct {
		Timestamp string `json:"timestamp"`
	} `json:"photoTakenTime"`
	GeoData struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"geoData"`
	Artist    string   `json:"artist"`
	Albums    []string `json:"albums"`
	Favorited bool     `json:"favorited"`
	Trashed   bool     `json:"trashed"`
}

// Takeout writes every original, decrypted and with a JSON of its metadata next
// to it, in outDir, which has to be empty.
func Takeout(ctx context.Context, dbPath, filesDir, outDir string, KEK []byte, oldFilesDirs ...string) error {
	if err := os.MkdirAll(outDir, 0700); err != nil {
		return fmt.Errorf("creating folder: %w", err)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty", outDir)
	}
	out, err := os.OpenRoot(outDir)
	if err != nil {
		return err
	}
	defer out.Close()

	userVault := NewVault(dbPath, filesDir, oldFilesDirs...)
	if err := userVault.SetUp(); err != nil {
		return err
	}
	defer func() {
		if err := userVault.ShutDown(); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()

	adder := &photoAdder{vault: userVault, kek: KEK}
	var photos []*pb.PhotoItem
	albums := map[string]string{} // name by id
	var since int64
	for {
		rows, _, more, err := userVault.Changes(ctx, since, 1000)
		if err != nil {
			return err
		}
		for _, row := range rows {
			since = row.Seq
			if row.Deleted {
				continue
			}
			item, err := adder.open(row.ID, row.Data)
			if err != nil {
				return fmt.Errorf("opening row %s: %w", row.ID, err)
			}
			if photo := item.GetPhoto(); photo != nil {
				photos = append(photos, photo)
			}
			if album := item.GetAlbum(); album != nil {
				albums[row.ID] = album.Name
			}
		}
		if !more {
			break
		}
	}

	// Without the extension, so a JSON cannot belong to two photos.
	taken := map[string]bool{}
	failed := 0
	for _, photo := range photos {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := path.Base(strings.ReplaceAll(photo.Filename, `\`, "/"))
		if name == "." || name == ".." || name == "/" {
			name = photo.OrigName
		}
		ext := path.Ext(name)
		base := strings.TrimSuffix(name, ext)
		stem := base
		for n := 2; taken[strings.ToLower(stem)]; n++ {
			stem = fmt.Sprintf("%s (%d)", base, n)
		}
		taken[strings.ToLower(stem)] = true

		if err := userVault.takeoutPhoto(out, stem+ext, photo, albums, KEK); err != nil {
			fmt.Printf("%s: %v\n", photo.Filename, err)
			failed++
		}
	}

	fmt.Printf("%d photos saved in %s\n", len(photos)-failed, outDir)
	if failed > 0 {
		return fmt.Errorf("%d photos could not be saved", failed)
	}
	return nil
}

func (v *Vault) takeoutPhoto(out *os.Root, name string, photo *pb.PhotoItem, albums map[string]string, KEK []byte) error {
	sealed, err := v.ReadFile(photo.OrigName)
	if err != nil {
		return fmt.Errorf("reading photo: %w", err)
	}
	plain, err := crypto.OpenGCM(sealed, KEK, []byte(photo.OrigName))
	if err != nil {
		return fmt.Errorf("decrypting photo: %w", err)
	}
	defer crypto.CleanBytes(plain)

	meta := takeoutMetadata{
		Title:       photo.Title,
		Description: photo.Description,
		Artist:      photo.Artist,
		Albums:      []string{},
		Favorited:   photo.Favorite,
		Trashed:     photo.TrashedAt != 0,
	}
	meta.PhotoTakenTime.Timestamp = strconv.FormatInt(photo.CapturedAt, 10)
	meta.GeoData.Latitude, meta.GeoData.Longitude = photo.Latitude, photo.Longitude
	for _, id := range photo.AlbumIds {
		if album, ok := albums[id]; ok {
			meta.Albums = append(meta.Albums, album)
		}
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}

	if err := out.WriteFile(name, plain, 0600); err != nil {
		return err
	}
	return out.WriteFile(name+".json", data, 0600)
}
