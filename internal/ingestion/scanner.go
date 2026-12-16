package ingestion

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"umbela-server/internal/crypto"
)

var supportedImageExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".heic": true,
	".webp": true,
}

// FileGroup joins JSON with image
type FileGroup struct {
	ImagePath string
	JSONPath  string
	Album     string
	zipFiles  map[string]*zip.File
}

func (g *FileGroup) read(path string) ([]byte, time.Time, error) {
	if f, ok := g.zipFiles[path]; ok {
		rc, err := f.Open()
		if err != nil {
			return nil, time.Time{}, err
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		return data, time.Now(), err
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	data, err := os.ReadFile(path)
	return data, info.ModTime(), err
}

func (g *FileGroup) sameContent(first, second string) bool {
	a, _, errA := g.read(first)
	b, _, errB := g.read(second)
	return errA == nil && errB == nil && crypto.ComputeSHA256Bytes(a) == crypto.ComputeSHA256Bytes(b)
}

// The folder is relative to root, which for a ZIP entry is the ZIP: a photo
// and its .json can come in different ZIPs.
func groupKey(root, dir, baseName string) string {
	if rel, err := filepath.Rel(root, dir); err == nil {
		dir = rel
	}
	return filepath.Join(dir, baseName)
}

// ScanDirectory groups the images in root, also the ones inside ZIP files,
// which are read in place. The ZIP files stay open until close is called.
func ScanDirectory(root string, lastDirIsAlbum bool) ([]*FileGroup, func(), error) {
	if _, err := os.Stat(root); err != nil {
		return nil, nil, err
	}

	var groups []*FileGroup
	groupMap := make(map[string]*FileGroup)
	zipFiles := make(map[string]*zip.File)

	var readers []*zip.ReadCloser
	closeZips := func() {
		for _, r := range readers {
			r.Close()
		}
	}

	scanFile := func(path string, root string) {
		ext := strings.ToLower(filepath.Ext(path))

		// Process supported images
		if supportedImageExts[ext] {
			baseName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			dir := filepath.Dir(path)
			key := groupKey(root, dir, baseName)
			group, exists := groupMap[key]
			if !exists {
				group = &FileGroup{zipFiles: zipFiles}
				groupMap[key] = group
				groups = append(groups, group)
			}
			if group.ImagePath == "" || group.sameContent(group.ImagePath, path) {
				group.ImagePath = path
			} else {
				group = &FileGroup{ImagePath: path, zipFiles: zipFiles}
				groupMap[key] = group
				groups = append(groups, group)
			}

			if lastDirIsAlbum && dir != root {
				group.Album = filepath.Base(dir)
			}
			return
		}

		// Process metadata in .json
		if ext == ".json" {
			fileName := strings.TrimSuffix(filepath.Base(path), ".json")
			var validNames []string
			for partialName := range strings.SplitSeq(fileName, ".") {
				extWithDot := "." + strings.ToLower(partialName)
				if _, ok := supportedImageExts[extWithDot]; ok {
					break
				}
				validNames = append(validNames, partialName)
			}
			baseName := strings.Join(validNames, ".")

			key := groupKey(root, filepath.Dir(path), baseName)
			if group, exists := groupMap[key]; exists {
				group.JSONPath = path
			} else {
				// We create a File Group, if there are no matching images it won't be counted.
				group := &FileGroup{JSONPath: path, zipFiles: zipFiles}
				groupMap[key] = group
				groups = append(groups, group)
			}
		}
	}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		if !strings.EqualFold(filepath.Ext(path), ".zip") {
			scanFile(path, root)
			return nil
		}

		r, err := zip.OpenReader(path)
		if err != nil {
			fmt.Printf("Error opening zip %v: %v\n", path, err)
			return nil
		}
		readers = append(readers, r)

		for _, f := range r.File {
			name := filepath.FromSlash(f.Name)
			if f.FileInfo().IsDir() || !filepath.IsLocal(name) {
				continue
			}
			entryPath := filepath.Join(path, name)
			zipFiles[entryPath] = f
			scanFile(entryPath, path)
		}
		return nil
	})

	if err != nil {
		closeZips()
		return nil, nil, fmt.Errorf("scanning directory: %w", err)
	}

	// Removing empty FileGroups
	var validGroups []*FileGroup
	for _, g := range groups {
		if len(g.ImagePath) > 0 {
			validGroups = append(validGroups, g)
		}
	}

	return validGroups, closeZips, nil
}
