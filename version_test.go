package main

import (
	"testing"
)

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in      string
		want    [4]int
		wantErr bool
	}{
		{"115.0.5790.170", [4]int{115, 0, 5790, 170}, false},
		{"149.0.7827.196", [4]int{149, 0, 7827, 196}, false},
		{"115", [4]int{115, 0, 0, 0}, false},
		{"115.0", [4]int{115, 0, 0, 0}, false},
		{"not-a-version", [4]int{0, 0, 0, 0}, true},
	}

	for _, c := range cases {
		v, err := parseVersion(c.in)
		if (err != nil) != c.wantErr {
			t.Fatalf("parseVersion(%q) error = %v, wantErr %v", c.in, err, c.wantErr)
		}
		if err != nil {
			continue
		}
		if v.Parts != c.want {
			t.Fatalf("parseVersion(%q) = %v, want %v", c.in, v.Parts, c.want)
		}
	}
}

func TestLatestVersion(t *testing.T) {
	entries := []versionEntry{
		{Version: "113.0.5672.0"},
		{Version: "115.0.5790.170"},
		{Version: "114.0.5735.90"},
	}
	got, err := latestVersion(entries)
	if err != nil {
		t.Fatal(err)
	}
	if got != "115.0.5790.170" {
		t.Fatalf("latestVersion = %q, want 115.0.5790.170", got)
	}
}

func TestLatestPrefix(t *testing.T) {
	entries := []versionEntry{
		{Version: "115.0.5790.100"},
		{Version: "115.0.5790.170"},
		{Version: "116.0.5845.96"},
	}
	got, err := latestPrefix(entries, "115")
	if err != nil {
		t.Fatal(err)
	}
	if got != "115.0.5790.170" {
		t.Fatalf("latestPrefix = %q, want 115.0.5790.170", got)
	}
}

func TestSortStringsDesc(t *testing.T) {
	versions := []string{
		"115.0.5790.2",
		"115.0.5790.10",
		"114.0.5735.90",
		"116.0.5845.96",
	}
	sortStringsDesc(versions)
	want := []string{"116.0.5845.96", "115.0.5790.10", "115.0.5790.2", "114.0.5735.90"}
	for i, v := range want {
		if versions[i] != v {
			t.Fatalf("sortStringsDesc = %v, want %v", versions, want)
		}
	}
}
