package vault

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/crypto"
	umbelaimage "umbela-server/internal/image"
	"umbela-server/internal/ingestion"

	"google.golang.org/protobuf/proto"
)

// Importing a folder tree must leave one album per folder, with its photos,
// and nothing readable on disk.
func TestAddPhotos(t *testing.T) {
	src := t.TempDir()
	for dst, shade := range map[string]uint8{
		"secretname.jpg": 40,
		"Viaje/a.jpg":    200,
		"Viaje/b.jpg":    40,  // same content as secretname.jpg
		"Boda/c.jpg":     200, // same content as Viaje/a.jpg
	} {
		img := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
		for i := range img.Pix {
			img.Pix[i] = shade
		}
		var raw bytes.Buffer
		if err := jpeg.Encode(&raw, img, nil); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(src, dst)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, raw.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	home := t.TempDir()
	ctx := context.Background()
	kek := make([]byte, 32)
	dbPath, filesDir := filepath.Join(home, "user.db"), filepath.Join(home, "files")
	if err := AddPhotos(ctx, dbPath, filesDir, src, true, kek); err != nil {
		t.Fatal(err)
	}

	v := NewVault(dbPath, filesDir)
	if err := v.SetUp(); err != nil {
		t.Fatal(err)
	}
	rows, _, _, err := v.Changes(ctx, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}

	names := map[string]string{} // album id -> name
	var photos []*pb.PhotoItem
	for _, row := range rows {
		data, err := crypto.DecryptBlob(row.Data, kek, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		var item pb.Item
		if err := proto.Unmarshal(data, &item); err != nil {
			t.Fatal(err)
		}
		if album := item.GetAlbum(); album != nil {
			names[row.ID] = album.Name
		}
		if photo := item.GetPhoto(); photo != nil {
			photos = append(photos, photo)
			for _, name := range []string{photo.ThumbName, photo.InterName, photo.OrigName} {
				sealed, err := v.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := crypto.OpenGCM(sealed, kek, []byte(name)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	counts := map[string]int{}
	for _, p := range photos {
		for _, id := range p.AlbumIds {
			counts[names[id]]++
		}
	}
	if len(photos) != 2 || len(names) != 2 || counts["Viaje"] != 2 || counts["Boda"] != 1 {
		t.Fatalf("want 2 photos, Viaje=2 and Boda=1, got %d %v", len(photos), counts)
	}
	if err := v.ShutDown(); err != nil {
		t.Fatal(err)
	}

	db, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secretname", "Viaje"} {
		if bytes.Contains(db, []byte(secret)) {
			t.Fatalf("%q is readable in the database", secret)
		}
	}
	files, err := os.ReadDir(filesDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 6 {
		t.Fatalf("want 6 files, got %d", len(files))
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".umb") {
			t.Fatalf("unexpected file %s", f.Name())
		}
	}
}

// A later `add` must reuse the albums of the earlier ones.
func TestAddReusesAlbums(t *testing.T) {
	ctx := context.Background()
	v := newTestVault(t)
	kek := make([]byte, 32)
	photo := &ingestion.NewPhoto{
		Filename: "a.jpg",
		Metadata: &umbelaimage.EXIFData{},
		Versions: &umbelaimage.ProcessResult{Thumb: []byte("t"), Inter: []byte("i")},
		Original: []byte("o"),
	}

	first, err := newPhotoAdder(ctx, v, kek)
	if err != nil {
		t.Fatal(err)
	}
	id := first.PhotoID([]byte("a"))
	if added, err := first.AddPhoto(ctx, id, "Viaje", photo); !added || err != nil {
		t.Fatal(added, err)
	}

	second, err := newPhotoAdder(ctx, v, kek)
	if err != nil {
		t.Fatal(err)
	}
	if second.albums["Viaje"] == "" || second.albums["Viaje"] != first.albums["Viaje"] {
		t.Fatalf("albums: %v then %v", first.albums, second.albums)
	}
	if exists, err := second.Has(ctx, id); !exists || err != nil {
		t.Fatal(exists, err)
	}
	// Twice in the same album writes nothing; another album is added.
	for _, album := range []string{"Viaje", "Boda"} {
		if err := second.AddToAlbum(ctx, id, album); err != nil {
			t.Fatal(err)
		}
	}
	row, err := v.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	item, err := second.open(id, row.Data)
	if err != nil || len(item.GetPhoto().AlbumIds) != 2 {
		t.Fatalf("albums of the photo: %v %v", item.GetPhoto().GetAlbumIds(), err)
	}
	// The same photo again: not added, and its files do not stay behind.
	if added, err := second.AddPhoto(ctx, id, "", photo); added || err != nil {
		t.Fatal(added, err)
	}
}
