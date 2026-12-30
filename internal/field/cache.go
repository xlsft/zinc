package field

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/xlsft/zinc/internal/storage"
)

const fieldTTL = 24 * time.Hour

// A report uses one lookup per device for PSI and one per device and scope
// for CrUX. After a provider error, still use other fresh cache entries.
type fieldLookup struct {
	endpoint, key string
	err           error
}

func (l *fieldLookup) get(scope, value, device string) fieldResult {
	path := ""
	if root, err := storage.CacheRoot(); err == nil {
		// Only normalized metrics go to disk. Do not use the API key as cache identity.
		id := sha256.Sum256([]byte(fmt.Sprintf("v1\x00%s\x00%t\x00%s\x00%s\x00%s", l.endpoint, l.key != "", scope, value, device)))
		path = filepath.Join(root, "field", fmt.Sprintf("%x.json", id))
		if data, ok := readCachedField(path); ok {
			return data
		}
	}
	if l.err != nil {
		return fieldResult{}
	}
	result, err := fetchField(l.endpoint, l.key, scope, value, device)
	if err != nil {
		if !errors.Is(err, ErrNoData) {
			l.err = err
		}
		return fieldResult{}
	}
	if path != "" {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err == nil {
			err = storage.WriteJSON(path, result)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: cannot cache field data: %v\n", err)
		}
	}
	return result
}

func readCachedField(path string) (fieldResult, bool) {
	var f fieldResult
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return f, false
	}
	age := time.Since(info.ModTime())
	if age < 0 || age >= fieldTTL {
		return f, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &f) != nil {
		return fieldResult{}, false
	}
	return f, len(f.Metrics)+len(f.Origin) > 0
}
