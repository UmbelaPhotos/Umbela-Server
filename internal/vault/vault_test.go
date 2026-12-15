package vault

import (
	"context"
	"path/filepath"
	"testing"
	"uuid"
)

func newTestVault(t *testing.T) *Vault {
	dir := t.TempDir()
	v := NewVault(filepath.Join(dir, "user.db"), filepath.Join(dir, "files"))
	if err := v.SetUp(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.ShutDown() })
	return v
}

func putRow(t *testing.T, v *Vault, op Op) int64 {
	applied, conflicts, err := v.Put(context.Background(), []Op{op})
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("put: %v, conflicts %v", err, conflicts)
	}
	return applied[0].Seq
}

func TestPutAndChanges(t *testing.T) {
	v := newTestVault(t)
	ctx := context.Background()
	a, b := uuid.NewV4().String(), uuid.NewV4().String()

	first := putRow(t, v, Op{ID: a, Data: []byte("1"), IsPhoto: true})
	if _, err := v.db.ExecContext(ctx, "UPDATE items SET ai_faces = 1 WHERE id = ?", a); err != nil {
		t.Fatal(err)
	}
	second := putRow(t, v, Op{ID: a, BaseSeq: first, Data: []byte("2"), IsPhoto: true})
	if second <= first {
		t.Fatalf("seq did not grow: %d then %d", first, second)
	}
	row, err := v.Get(ctx, a)
	if err != nil || row.AIFaces == nil || *row.AIFaces != 1 || *row.AISearch != 0 {
		t.Fatalf("the model columns were lost: %+v %v", row, err)
	}

	// A stale write changes nothing, not even the other op of the batch.
	_, conflicts, err := v.Put(ctx, []Op{
		{ID: b, Data: []byte("b")},
		{ID: a, BaseSeq: first, Data: []byte("stale")},
	})
	if err != nil || len(conflicts) != 1 || conflicts[0].Seq != second {
		t.Fatalf("want one conflict, got %v %v", conflicts, err)
	}
	if row, _ := v.Get(ctx, b); row != nil {
		t.Fatal("half of a batch was written")
	}

	// Deleted rows stay as tombstones and can be written again.
	third := putRow(t, v, Op{ID: a, BaseSeq: second, Deleted: true})
	fourth := putRow(t, v, Op{ID: a, Data: []byte("again"), IsPhoto: true})
	if third <= second || fourth <= third {
		t.Fatalf("seq was given twice: %d %d %d", second, third, fourth)
	}
	putRow(t, v, Op{ID: b, Data: []byte("album")})

	items, last, more, err := v.Changes(ctx, 0, 1)
	if err != nil || !more || len(items) != 1 || items[0].ID != a || last != fourth+1 {
		t.Fatalf("changes: %v %d %v %v", items, last, more, err)
	}
	items, _, more, err = v.Changes(ctx, fourth, 10)
	if err != nil || more || len(items) != 1 || items[0].AIFaces != nil {
		t.Fatalf("changes after %d: %v %v %v", fourth, items, more, err)
	}
}

func TestFiles(t *testing.T) {
	v := newTestVault(t)
	name := uuid.NewV4().String()
	if err := v.WriteFile(name, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := v.WriteFile(name, []byte("y")); err != ErrFileExists {
		t.Fatalf("overwrote a file: %v", err)
	}
	if data, err := v.ReadFile(name); err != nil || string(data) != "x" {
		t.Fatalf("read %q %v", data, err)
	}
	for _, bad := range []string{"", "../server.bin", "..", name + "/..", "{" + name + "}"} {
		if _, err := v.ReadFile(bad); err != ErrInvalidName {
			t.Fatalf("%q was accepted: %v", bad, err)
		}
	}
	if err := v.RemoveFile(name); err != nil {
		t.Fatal(err)
	}
	if err := v.RemoveFile(name); err != nil {
		t.Fatalf("removing twice: %v", err)
	}
}
