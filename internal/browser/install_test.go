package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestConcurrentPublish(t *testing.T) {
	dir := filepath.Join(testHome(t), "install")
	var calls atomic.Int32
	prepare := func(tmp, dest string) error {
		calls.Add(1)
		return os.WriteFile(filepath.Join(dest, "browser"), []byte("ok"), 0755)
	}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- publish(context.Background(), "browser", dir, []string{"browser"}, prepare) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("prepared %d times", calls.Load())
	}
}
func TestFailedPublish(t *testing.T) {
	dir := filepath.Join(testHome(t), "install")
	for _, failure := range []error{nil, errors.New("interrupted")} {
		err := publish(context.Background(), "browser", dir, []string{"browser"}, func(tmp, dest string) error { return failure })
		if err == nil {
			t.Fatal("accepted incomplete install")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("partial install visible")
		}
	}
}
func TestPruneDuringRun(t *testing.T) {
	testHome(t)
	l, err := cacheLock(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := Prune(nil); err == nil {
		t.Fatal("pruned busy cache")
	}
}

func TestManifestDetectsIncompleteOrChangedBuild(t *testing.T) {
	dir := t.TempDir()
	paths := []string{"browser"}
	file := filepath.Join(dir, "browser")
	fixtureFile(t, file, "valid")
	if _, err := readyBinary("build", dir, paths); err == nil {
		t.Fatal("accepted missing manifest")
	}
	if err := recordInstall("build", dir, paths); err != nil {
		t.Fatal(err)
	}
	if _, err := readyBinary("other", dir, paths); err == nil {
		t.Fatal("accepted wrong build")
	}
	if got, err := readyBinary("build", dir, paths); err != nil || got != file {
		t.Fatalf("%q, %v", got, err)
	}
	fixtureFile(t, file, "truncated")
	if _, err := readyBinary("build", dir, paths); err == nil {
		t.Fatal("accepted changed binary")
	}
}
