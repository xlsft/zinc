package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManagedBuildLifetime(t *testing.T) {
	home := testHome(t)
	b, err := chromeBrowser()
	if err != nil {
		t.Fatal(err)
	}
	const v = "155.0.8059.84"
	path := filepath.Join(home, ".zinc", "cache", v, b.paths[0])
	fixtureFile(t, path, "binary")
	m := Manager{}
	failure := errors.New("browser failed to start")
	err = m.WithBuild(context.Background(), v, true, func(build Build) error {
		if build.Path != path || build.Name != "chrome" || build.Version != v {
			t.Fatalf("build = %+v", build)
		}
		if err := Prune(nil); err == nil {
			t.Fatal("prune removed the active build")
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err := Prune(nil); err != nil {
		t.Fatalf("build lock leaked after failure: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("build still present")
	}
}

func TestCancelWaitingForBuildLock(t *testing.T) {
	testHome(t)
	lock, err := cacheLock(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Millisecond)
	defer cancel()
	err = (Manager{}).WithBuild(ctx, "chrome@stable", true, func(Build) error {
		t.Fatal("used a browser while cache was exclusively locked")
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}
}
