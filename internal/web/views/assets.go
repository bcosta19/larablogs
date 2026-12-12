package views

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"sync"
)

var (
	assetsMu      sync.RWMutex
	assetVersions = map[string]string{}
)

// SetAssets fingerprints the static files so their URLs change whenever the content does.
func SetAssets(files fs.FS) error {
	versions := map[string]string{}
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		versions[path] = hex.EncodeToString(sum[:6])
		return nil
	})
	if err != nil {
		return err
	}
	assetsMu.Lock()
	assetVersions = versions
	assetsMu.Unlock()
	return nil
}

// Asset returns the versioned URL of a static file.
func Asset(name string) string {
	assetsMu.RLock()
	v := assetVersions[name]
	assetsMu.RUnlock()
	if v == "" {
		return "/static/" + name
	}
	return "/static/" + name + "?v=" + v
}
