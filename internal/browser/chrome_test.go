package browser

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

func TestChromeChannel(t *testing.T) {
	root := filepath.Join(testHome(t), ".zinc")
	b, err := chromeBrowser()
	if err != nil {
		t.Fatal(err)
	}
	plat, _ := platform()
	const v = "115.0.0.1"
	fixtureFile(t, filepath.Join(root, "cache", v, b.paths[0]), "ok")
	fixtureFile(t, filepath.Join(root, "cache", "116.0.0.0", b.paths[0]), "newer")
	data := fmt.Sprintf(`{"channels":{"Stable":{"version":"%[1]s","downloads":{"chrome":[{"platform":"%[2]s","url":"https://storage.googleapis.com/chrome-for-testing-public/%[1]s/%[2]s/chrome.zip"}]}}}}`, v, plat)
	fixtureFile(t, filepath.Join(root, "chrome-channels.json"), data)
	if _, err := b.ensure(context.Background(), Manager{}, "stable", true); err == nil {
		t.Fatal("invented offline channel")
	}
	for _, offline := range []bool{false, true} {
		got, err := b.ensure(context.Background(), Manager{}, "stable", offline)
		if err != nil || got.version != v {
			t.Fatalf("stable: %v %v", got, err)
		}
		b.channel = func(context.Context, Manager, string) (string, string, error) {
			t.Fatal("unexpected channel request")
			return "", "", nil
		}
	}
}
