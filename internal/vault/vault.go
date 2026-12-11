package vault

import (
	"fmt"
	"sync"
	"umbela-server/internal/background"
	"umbela-server/internal/config"
	"umbela-server/internal/db"
	"umbela-server/internal/image"
	"umbela-server/internal/search"

	"github.com/uptrace/bun"
)

type Vault struct {
	path           string
	db             *bun.DB
	procMu         sync.Mutex
	imageProcessor *image.Processor // started with the first image
	config         *config.VaultConfig

	// mu protects db and the DEK: requests hold it for reading (see Acquire),
	// Lock and Unlock take it for writing.
	mu sync.RWMutex

	background background.Service

	searchMu    sync.Mutex
	search      *search.Engine
	searchModel string // hash of the user model in search, "" for the bundled one
}

// NewVault returns a vault; with a nil cfg it starts locked.
func NewVault(path string, cfg *config.VaultConfig) *Vault {
	return &Vault{
		path:   path,
		config: cfg,
	}
}

func (v *Vault) SetUp() error {
	var err error
	v.db, err = db.InitDB(v.path, v.config.DEK)
	if err != nil {
		return err
	}
	fmt.Println("Connected to db")
	return nil
}

func (v *Vault) ShutDown() error {
	v.closeSearchEngine()

	v.procMu.Lock()
	if v.imageProcessor != nil {
		v.imageProcessor.Shutdown()
		v.imageProcessor = nil
	}
	v.procMu.Unlock()

	if v.db != nil {
		err := db.Close(v.db)
		v.db = nil
		if err != nil {
			return err
		}
	}

	return nil
}

// processor starts libvips the first time an image arrives.
func (v *Vault) processor() (*image.Processor, error) {
	v.procMu.Lock()
	defer v.procMu.Unlock()
	if v.imageProcessor == nil {
		p, err := image.NewProcessor(v.config.ThumbsDir, v.config.IntersDir, 320, 0, 1080, 0)
		if err != nil {
			return nil, err
		}
		v.imageProcessor = p
	}
	return v.imageProcessor, nil
}
