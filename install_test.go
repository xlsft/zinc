package main

import (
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
		go func() { results <- publish("browser", dir, []string{"browser"}, prepare) }()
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
		err := publish("browser", dir, []string{"browser"}, func(tmp, dest string) error { return failure })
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
	l, err := cacheLock(false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := cmdCachePrune(); err == nil {
		t.Fatal("pruned busy cache")
	}
}
