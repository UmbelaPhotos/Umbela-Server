package vault

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"uuid"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/crypto"
	"umbela-server/internal/image"
	"umbela-server/internal/ingestion"

	"google.golang.org/protobuf/proto"
)

// AddPhotos encrypts the photos of a folder into the vault. It works with the
// server running or not.
func AddPhotos(ctx context.Context, dbPath, filesDir, addImagesPath string, lastDirIsAlbum bool, KEK []byte) error {
	userVault := NewVault(dbPath, filesDir)
	if err := userVault.SetUp(); err != nil {
		return err
	}
	defer func() {
		if err := userVault.ShutDown(); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()

	adder, err := newPhotoAdder(ctx, userVault, KEK)
	if err != nil {
		return err
	}

	extractDir, err := os.MkdirTemp(addImagesPath, "umbela-extract-*")
	if err != nil {
		return fmt.Errorf("creating directory: %w", err)
	}
	defer os.RemoveAll(extractDir)

	directoryFileGroups, err := ingestion.ScanDirectory(addImagesPath, extractDir, lastDirIsAlbum)
	if err != nil {
		return err
	}

	processor, err := image.NewProcessor(320, 0, 1080, 0)
	if err != nil {
		return err
	}
	defer processor.Shutdown()

	ingestion.IngestPhotos(ctx, directoryFileGroups, processor, adder, false)

	// Whoever adds a photo analyzes it, once they are all safe.
	if len(adder.added) > 0 {
		if err := adder.applyAI(ctx, adder.added); err != nil {
			fmt.Printf("The photos were added but not analyzed, run apply-ai later: %v\n", err)
		}
	}
	return nil
}

// How many times a write that collides with the running server is tried again.
const attempts = 3

var errBusy = errors.New("the row kept changing, try again")

// photoAdder encrypts photos and albums into the vault.
type photoAdder struct {
	vault *Vault
	kek   []byte

	mu     sync.Mutex        // albums, photos joining one, and added
	albums map[string]string // id by name
	added  []string          // photos this run saved
}

// newPhotoAdder reads the albums there are, to add photos to them by name.
func newPhotoAdder(ctx context.Context, v *Vault, KEK []byte) (*photoAdder, error) {
	a := &photoAdder{vault: v, kek: KEK, albums: map[string]string{}}
	var since int64
	for {
		rows, _, more, err := v.Changes(ctx, since, 1000)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			since = row.Seq
			if row.Deleted {
				continue
			}
			item, err := a.open(row.ID, row.Data)
			if err != nil {
				return nil, fmt.Errorf("opening row %s: %w", row.ID, err)
			}
			if album := item.GetAlbum(); album != nil {
				a.albums[album.Name] = row.ID
			}
		}
		if !more {
			return a, nil
		}
	}
}

func (a *photoAdder) open(id string, sealed []byte) (*pb.Item, error) {
	data, err := crypto.DecryptBlob(sealed, a.kek, id)
	if err != nil {
		return nil, err
	}
	var item pb.Item
	return &item, proto.Unmarshal(data, &item)
}

// put writes a row; false means it collided.
func (a *photoAdder) put(ctx context.Context, id string, baseSeq int64, item *pb.Item) (bool, error) {
	data, err := proto.Marshal(item)
	if err != nil {
		return false, err
	}
	sealed, err := crypto.EncryptBlob(data, a.kek, id)
	if err != nil {
		return false, err
	}
	_, conflicts, err := a.vault.Put(ctx, []Op{{
		ID:      id,
		BaseSeq: baseSeq,
		Data:    sealed,
		IsPhoto: item.GetPhoto() != nil,
	}})
	return len(conflicts) == 0, err
}

// PhotoID is the id of the photo with that original.
func (a *photoAdder) PhotoID(original []byte) string {
	hash := sha256.Sum256(original)
	return crypto.PhotoID(a.kek, hash[:])
}

func (a *photoAdder) Has(ctx context.Context, id string) (bool, error) {
	row, err := a.vault.Get(ctx, id)
	return row != nil && !row.Deleted, err
}

// update reads a row, changes it and writes it back. change returns false when
// there is nothing to write.
func (a *photoAdder) update(ctx context.Context, id string, change func(*pb.Item) bool) error {
	for range attempts {
		row, err := a.vault.Get(ctx, id)
		if err != nil {
			return err
		}
		if row == nil || row.Deleted {
			return nil
		}
		item, err := a.open(id, row.Data)
		if err != nil {
			return err
		}
		if !change(item) {
			return nil
		}
		written, err := a.put(ctx, id, row.Seq, item)
		if err != nil || written {
			return err
		}
	}
	return errBusy
}

// albumID finds the album of that name or creates it. An album without cover
// gets cover.
func (a *photoAdder) albumID(ctx context.Context, name, cover string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if id, ok := a.albums[name]; ok {
		return id, a.update(ctx, id, func(item *pb.Item) bool {
			album := item.GetAlbum()
			if album == nil || album.CoverPhotoId != "" {
				return false
			}
			album.CoverPhotoId = cover
			return true
		})
	}

	id := uuid.NewV4().String()
	written, err := a.put(ctx, id, 0, &pb.Item{Kind: &pb.Item_Album{Album: &pb.AlbumItem{
		Name:         name,
		CoverPhotoId: cover,
		UpdatedAt:    time.Now().Unix(),
	}}})
	if err != nil {
		return "", fmt.Errorf("creating album %q: %w", name, err)
	}
	if !written {
		return "", errBusy
	}
	a.albums[name] = id
	return id, nil
}

// AddToAlbum puts a photo the vault already has in the album of that name.
func (a *photoAdder) AddToAlbum(ctx context.Context, photoID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	albumID, err := a.albumID(ctx, name, photoID)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.update(ctx, photoID, func(item *pb.Item) bool {
		photo := item.GetPhoto()
		if photo == nil {
			return false
		}
		for _, id := range photo.AlbumIds {
			if id == albumID {
				return false
			}
		}
		photo.AlbumIds = append(photo.AlbumIds, albumID)
		return true
	})
}

// AddPhoto writes the three files and then the row. It returns false when
// another worker saved the same photo first.
func (a *photoAdder) AddPhoto(ctx context.Context, id, albumName string, p *ingestion.NewPhoto) (bool, error) {
	photo := &pb.PhotoItem{
		Filename:    p.Filename,
		Title:       p.Metadata.Title,
		Description: p.Metadata.Description,
		Artist:      p.Metadata.Artist,
		Width:       int32(p.Versions.Width),
		Height:      int32(p.Versions.Height),
		CapturedAt:  p.Metadata.CapturedAt,
		Latitude:    p.Metadata.Latitude,
		Longitude:   p.Metadata.Longitude,
		Blurhash:    p.Versions.Blurhash,
		AddedAt:     p.AddedAt,
		ThumbName:   uuid.NewV4().String(),
		InterName:   uuid.NewV4().String(),
		OrigName:    uuid.NewV4().String(),
	}

	if albumName = strings.TrimSpace(albumName); albumName != "" {
		albumID, err := a.albumID(ctx, albumName, id)
		if err != nil {
			return false, err
		}
		photo.AlbumIds = []string{albumID}
	}

	// The files are removed if the photo does not end up in the DB.
	saved := false
	defer func() {
		if !saved {
			for _, name := range []string{photo.ThumbName, photo.InterName, photo.OrigName} {
				a.vault.RemoveFile(name)
			}
		}
	}()

	for name, data := range map[string][]byte{
		photo.ThumbName: p.Versions.Thumb,
		photo.InterName: p.Versions.Inter,
		photo.OrigName:  p.Original,
	} {
		sealed, err := crypto.SealGCM(data, a.kek, []byte(name))
		if err != nil {
			return false, fmt.Errorf("encrypting file: %w", err)
		}
		if err := a.vault.WriteFile(name, sealed); err != nil {
			return false, err
		}
	}

	written, err := a.put(ctx, id, 0, &pb.Item{Kind: &pb.Item_Photo{Photo: photo}})
	if err != nil {
		return false, fmt.Errorf("guardando en BD: %w", err)
	}
	if !written {
		if albumName != "" {
			return false, a.AddToAlbum(ctx, id, albumName)
		}
		return false, nil
	}
	saved = true
	a.mu.Lock()
	a.added = append(a.added, id)
	a.mu.Unlock()
	return true, nil
}
