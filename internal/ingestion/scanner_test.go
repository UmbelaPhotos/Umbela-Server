package ingestion

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestScanDirectorySameName(t *testing.T) {
	root := t.TempDir()
	for name, files := range map[string]map[string]string{
		"takeout-1.zip": {
			"2023/IMG_0001.jpg": "one",
			"2024/IMG_0001.jpg": "two",
			"2024/IMG_0002.jpg": "same",
			"2024/IMG_0003.jpg": "first",
			"2024/IMG_0004.jpg": "split",
		},
		"takeout-2.zip": {
			"2024/IMG_0002.jpg":      "same",
			"2024/IMG_0003.jpg":      "second",
			"2024/IMG_0004.jpg.json": "{}",
		},
	} {
		f, err := os.Create(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		for path, content := range files {
			entry, err := w.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	groups, closeZips, err := ScanDirectory(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer closeZips()

	got := map[string]bool{}
	for _, g := range groups {
		data, _, err := g.read(g.ImagePath)
		if err != nil {
			t.Fatal(err)
		}
		got[string(data)] = g.JSONPath != ""
	}
	// Whether each photo got a .json.
	want := map[string]bool{"one": false, "two": false, "same": false, "first": false, "second": false, "split": true}
	if len(groups) != len(want) {
		t.Fatalf("want %d photos, got %d: %v", len(want), len(groups), got)
	}
	for content, withJSON := range want {
		if json, ok := got[content]; !ok || json != withJSON {
			t.Errorf("%s: found %v, with json %v, want %v", content, ok, json, withJSON)
		}
	}
}

func TestScanDirectoryAlbums(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"loose.jpg", "Viaje/a.jpg", "Viaje/b.png", "Boda/c.jpg"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	albums := func(lastDirIsAlbum bool) map[string]string {
		groups, closeZips, err := ScanDirectory(root, lastDirIsAlbum)
		if err != nil {
			t.Fatal(err)
		}
		defer closeZips()
		out := map[string]string{}
		for _, g := range groups {
			out[filepath.Base(g.ImagePath)] = g.Album
		}
		return out
	}

	got := albums(true)
	want := map[string]string{"loose.jpg": "", "a.jpg": "Viaje", "b.png": "Viaje", "c.jpg": "Boda"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: album %q, want %q", k, got[k], v)
		}
	}

	for k, v := range albums(false) {
		if v != "" {
			t.Errorf("--no-albums: %s still has album %q", k, v)
		}
	}
}
