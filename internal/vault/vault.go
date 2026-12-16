package vault

import (
	"fmt"
	"os"

	"umbela-server/internal/db"

	"github.com/uptrace/bun"
)

// Vault is the library of a user: its encrypted rows and files. Nothing here
// can read them.
type Vault struct {
	dbPath string
	files  string // folder of the .umb files, shared by every user
	old    []string // previous folders, only read
	db     *bun.DB
}

func NewVault(dbPath, filesDir string, oldFilesDirs ...string) *Vault {
	return &Vault{
		dbPath: dbPath,
		files:  filesDir,
		old:    oldFilesDirs,
	}
}

func (v *Vault) SetUp() error {
	if err := os.MkdirAll(v.files, 0700); err != nil {
		return fmt.Errorf("creating files dir: %w", err)
	}
	var err error
	v.db, err = db.InitDB(v.dbPath)
	return err
}

func (v *Vault) ShutDown() error {
	err := db.Close(v.db)
	v.db = nil
	return err
}
