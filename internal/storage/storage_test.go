package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFailedRenameLeavesNoPartialFile(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "existing")
	if err := os.Mkdir(dst, 0700); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(dst, []byte("data")); err == nil {
		t.Fatal("replaced a directory with a file")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || !files[0].IsDir() || files[0].Name() != "existing" {
		t.Fatalf("unexpected files after failed publication: %v, %v", files, err)
	}
}
