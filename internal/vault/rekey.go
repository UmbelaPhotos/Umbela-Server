package vault

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/config"
	"umbela-server/internal/crypto"

	"github.com/schollz/progressbar/v3"
	"github.com/uptrace/bun"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// rekeyPath is the file that exists while a password change is not finished:
// the new KEK, encrypted with the old one.
func rekeyPath(userPath string) string { return userPath + ".rekey" }

// Rekeying tells if a password change of this user was started and not finished.
func Rekeying(userPath string) bool {
	_, err := os.Stat(rekeyPath(userPath))
	return err == nil
}

// PendingKEK returns the new KEK of a password change that was cut short, nil
// when there is none.
func PendingKEK(userPath string, KEK []byte) ([]byte, error) {
	sealed, err := os.ReadFile(rekeyPath(userPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	newKEK, err := crypto.DecryptGCM(sealed, KEK)
	if err != nil {
		// KEK is already the new one: it finished and only the file was left.
		return nil, os.Remove(rekeyPath(userPath))
	}
	return newKEK, nil
}

type rekeyRow struct {
	id   string
	item *pb.Item
}

type rekeyer struct {
	vault          *Vault
	oldKEK, newKEK []byte
}

// ChangeKEK encrypts everything of a user again with newKEK, in place. The key
// file is the last thing to change, so when it is cut short the old KEK still
// opens the user and calling it again finishes the job.
func ChangeKEK(ctx context.Context, userPath string, oldKEK, newKEK []byte) error {
	serverKeyCfg, err := config.LoadServerKeyConfig(userPath, oldKEK)
	if err != nil {
		return fmt.Errorf("reading server key configuration: %w", err)
	}
	defer func() { crypto.CleanBytes(serverKeyCfg.SK, serverKeyCfg.PreSK) }()

	serverCfg, err := config.LoadServerConfig(serverKeyCfg.ServerPath, serverKeyCfg.SK, serverKeyCfg.PreSK)
	if err != nil {
		return fmt.Errorf("reading server configuration: %w", err)
	}

	userVault := NewVault(serverCfg.DBPath, serverCfg.FilesDir, serverCfg.OldFilesDirs...)
	if err := userVault.SetUp(); err != nil {
		return err
	}
	defer func() {
		if err := userVault.ShutDown(); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()

	r := &rekeyer{vault: userVault, oldKEK: oldKEK, newKEK: newKEK}
	rows, err := r.pending(ctx)
	if err != nil {
		return err
	}

	if !Rekeying(userPath) {
		// A disk that is not connected would leave its photos with the old KEK.
		if err := r.checkFiles(rows); err != nil {
			return err
		}
		sealed, err := crypto.EncryptGCM(newKEK, oldKEK)
		if err != nil {
			return err
		}
		if err := writeSynced(rekeyPath(userPath), sealed); err != nil {
			return err
		}
	}

	// Albums and people go first: a photo changes its id together with the
	// covers that point to it.
	var photos []rekeyRow
	covers := map[string][]string{} // albums and people by their cover photo
	for _, row := range rows.old {
		if row.item.GetPhoto() != nil {
			photos = append(photos, row)
			continue
		}
		for _, name := range row.item.GetModel().GetPartNames() {
			if _, err := r.file(name); err != nil {
				return err
			}
		}
		if err := r.save(ctx, userVault.db, row.id, row.id, row.item); err != nil {
			return err
		}
	}
	for _, row := range append(rows.done, rows.old...) {
		if cover := coverOf(row.item); cover != "" {
			covers[cover] = append(covers[cover], row.id)
		}
	}

	bar := progressbar.Default(int64(len(photos)), "Encrypting photos")
	for _, row := range photos {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.photo(ctx, row, covers[row.id]); err != nil {
			return err
		}
		_ = bar.Add(1)
	}

	serverCfg.LoginKey = crypto.LoginKey(newKEK).Public().(ed25519.PublicKey)
	if err := serverCfg.Save(serverKeyCfg.SK); err != nil {
		return fmt.Errorf("saving server configuration: %w", err)
	}
	if err := serverKeyCfg.Save(newKEK); err != nil {
		return fmt.Errorf("saving server key configuration: %w", err)
	}
	return os.Remove(rekeyPath(userPath))
}

func coverOf(item *pb.Item) string {
	if album := item.GetAlbum(); album != nil {
		return album.CoverPhotoId
	}
	return item.GetPerson().GetCoverPhotoId()
}

type rekeyRows struct {
	old  []rekeyRow // still with the old KEK
	done []rekeyRow // already with the new one, from a run that was cut short
}

func (r *rekeyer) pending(ctx context.Context) (rekeyRows, error) {
	var out rekeyRows
	var since int64
	for {
		rows, _, more, err := r.vault.Changes(ctx, since, 1000)
		if err != nil {
			return out, err
		}
		for _, row := range rows {
			since = row.Seq
			if row.Deleted {
				continue
			}
			done := true
			data, err := crypto.DecryptBlob(row.Data, r.newKEK, row.ID)
			if err != nil {
				done = false
				data, err = crypto.DecryptBlob(row.Data, r.oldKEK, row.ID)
			}
			if err != nil {
				fmt.Printf("row %s cannot be decrypted, it is left as it is\n", row.ID)
				continue
			}
			var item pb.Item
			if err := proto.Unmarshal(data, &item); err != nil {
				return out, fmt.Errorf("reading row %s: %w", row.ID, err)
			}
			if fromNewer(item.ProtoReflect()) {
				return out, errors.New("your library has data from a newer version of Umbela, update umbela-cli and try again")
			}
			if done {
				out.done = append(out.done, rekeyRow{row.ID, &item})
			} else {
				out.old = append(out.old, rekeyRow{row.ID, &item})
			}
		}
		if !more {
			return out, nil
		}
	}
}

// fromNewer tells if m has fields this version does not know. They could name
// files, which would be left with the old KEK.
func fromNewer(m protoreflect.Message) bool {
	found := len(m.GetUnknown()) > 0
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.Message() == nil:
		case fd.IsList():
			for i := 0; i < v.List().Len() && !found; i++ {
				found = fromNewer(v.List().Get(i).Message())
			}
		default:
			found = found || fromNewer(v.Message())
		}
		return !found
	})
	return found
}

func fileNames(item *pb.Item) []string {
	if photo := item.GetPhoto(); photo != nil {
		var names []string
		for _, name := range []string{photo.OrigName, photo.InterName, photo.ThumbName} {
			if name != "" {
				names = append(names, name)
			}
		}
		return names
	}
	return item.GetModel().GetPartNames()
}

func (r *rekeyer) checkFiles(rows rekeyRows) error {
	missing, example := 0, ""
	for _, row := range rows.old {
		for _, name := range fileNames(row.item) {
			path, err := r.vault.path(name)
			if err != nil {
				return err
			}
			if _, ok := r.vault.find(path); !ok {
				missing++
				example = name + ".umb"
			}
		}
	}
	if missing > 0 {
		return fmt.Errorf("%d files of your library are missing (for example %s). If they are on another disk, connect it and try again. Nothing was changed", missing, example)
	}
	return nil
}

// file encrypts a file again and returns what is in it, nil when no KEK opens it.
func (r *rekeyer) file(name string) ([]byte, error) {
	path, err := r.vault.path(name)
	if err != nil {
		return nil, err
	}
	path, _ = r.vault.find(path)
	sealed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if plain, err := crypto.OpenGCM(sealed, r.newKEK, []byte(name)); err == nil {
		return plain, nil
	}
	plain, err := crypto.OpenGCM(sealed, r.oldKEK, []byte(name))
	if err != nil {
		fmt.Printf("\n%s cannot be decrypted, it is left as it is\n", path)
		return nil, nil
	}
	resealed, err := crypto.SealGCM(plain, r.newKEK, []byte(name))
	if err != nil {
		return nil, err
	}
	return plain, writeSynced(path, resealed)
}

// photo encrypts the files of a photo and then its row, which changes its id:
// the id of a photo is made with the KEK.
func (r *rekeyer) photo(ctx context.Context, row rekeyRow, covered []string) error {
	photo := row.item.GetPhoto()
	newID := row.id
	for _, name := range fileNames(row.item) {
		plain, err := r.file(name)
		if err != nil {
			return err
		}
		if name == photo.OrigName && plain != nil {
			hash := sha256.Sum256(plain)
			newID = crypto.PhotoID(r.newKEK, hash[:])
		}
		crypto.CleanBytes(plain)
	}

	return r.vault.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := r.save(ctx, tx, row.id, newID, row.item); err != nil {
			return err
		}
		if newID == row.id {
			return nil
		}
		// The old id stays as deleted, so the phones drop it when they sync.
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO items (id, deleted) VALUES (?, 1)`, row.id); err != nil {
			return err
		}
		for _, id := range covered {
			current, err := get(ctx, tx, id)
			if err != nil {
				return err
			}
			if current == nil || current.Deleted {
				continue
			}
			data, err := crypto.DecryptBlob(current.Data, r.newKEK, id)
			if err != nil {
				return err
			}
			var item pb.Item
			if err := proto.Unmarshal(data, &item); err != nil {
				return err
			}
			if album := item.GetAlbum(); album != nil {
				album.CoverPhotoId = newID
			} else if person := item.GetPerson(); person != nil {
				person.CoverPhotoId = newID
			}
			if err := r.save(ctx, tx, id, id, &item); err != nil {
				return err
			}
		}
		return nil
	})
}

// save writes a row with the new KEK as newID, keeping what the models did to id.
func (r *rekeyer) save(ctx context.Context, idb bun.IDB, id, newID string, item *pb.Item) error {
	data, err := proto.Marshal(item)
	if err != nil {
		return err
	}
	sealed, err := crypto.EncryptBlob(data, r.newKEK, newID)
	if err != nil {
		return err
	}
	_, err = idb.ExecContext(ctx,
		`INSERT OR REPLACE INTO items (id, deleted, data, ai_faces, ai_search, ai_labels)
		 SELECT ?, 0, ?, ai_faces, ai_search, ai_labels FROM items WHERE id = ?`,
		newID, sealed, id)
	if err != nil {
		return fmt.Errorf("writing item: %w", err)
	}
	return nil
}

// writeSynced replaces a file so that after a power cut it is the old one or the new one.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path + ".tmp")
		return err
	}
	return os.Rename(path+".tmp", path)
}
