package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"uuid"

	"umbela-server/internal/ai"
	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/crypto"
)

// Small enough to travel over Tor again when a download is cut short.
const modelPartSize = 8 << 20

// AddModel checks a detection or classification model and encrypts it into the
// vault. It works with the server running or not.
func AddModel(ctx context.Context, dbPath, filesDir, path, name string, detection bool, threshold float32, KEK []byte) (*pb.ModelItem, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading the model: %w", err)
	}
	labeler, err := ai.NewLabeler(data, detection, threshold)
	if err != nil {
		return nil, err
	}
	defer labeler.Close()
	if err := labeler.Check(); err != nil {
		return nil, err
	}

	userVault := NewVault(dbPath, filesDir)
	if err := userVault.SetUp(); err != nil {
		return nil, err
	}
	defer func() {
		if err := userVault.ShutDown(); err != nil {
			fmt.Printf("closing vault: %v\n", err)
		}
	}()
	adder := &photoAdder{vault: userVault, kek: KEK}

	hash := sha256.Sum256(data)
	model := labeler.Item()
	model.Name, model.Sha256 = name, hex.EncodeToString(hash[:])
	model.Size, model.PartSize = int64(len(data)), modelPartSize

	l, err := adder.library(ctx)
	if err != nil {
		return nil, err
	}
	for _, old := range l.models {
		if old.Sha256 == model.Sha256 {
			return nil, fmt.Errorf("that file was already added as %q", old.Name)
		}
	}

	// The parts are removed if the model does not end up in the DB.
	saved := false
	defer func() {
		if !saved {
			for _, part := range model.PartNames {
				userVault.RemoveFile(part)
			}
		}
	}()
	for from := 0; from < len(data); from += modelPartSize {
		part := uuid.NewV4().String()
		sealed, err := crypto.SealGCM(data[from:min(from+modelPartSize, len(data))], KEK, []byte(part))
		if err != nil {
			return nil, fmt.Errorf("encrypting the model: %w", err)
		}
		if err := userVault.WriteFile(part, sealed); err != nil {
			return nil, err
		}
		model.PartNames = append(model.PartNames, part)
	}

	written, err := adder.put(ctx, uuid.NewV4().String(), 0, &pb.Item{Kind: &pb.Item_Model{Model: model}})
	if err != nil {
		return nil, fmt.Errorf("saving the model: %w", err)
	}
	if !written {
		return nil, errBusy
	}
	saved = true
	return model, nil
}
