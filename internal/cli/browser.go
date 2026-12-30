package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/xlsft/zinc/internal/storage"
)

type browser struct {
	regular  func(string) bool
	env      []string
	profile  func(args []string, path string) []string
	name     string
	channels []string
	channel  func(string) (version, source string, err error)
	paths    []string
	valid    func(version string) bool
	releases func() (map[string]string, error) // exact version -> platform download
	install  func(version, source, tmp, dest string) error
}

var managed = map[string]func() (browser, error){
	"chrome":  chromeBrowser,
	"firefox": firefoxBrowser,
}

func selector(arg string, list bool) (browser, string, error) {
	name, query, explicit := strings.Cut(arg, "@")
	if !explicit {
		if list && managed[arg] != nil {
			query = ""
		} else {
			name, query = "chrome", arg
		}
	}
	factory := managed[name]
	if factory == nil {
		return browser{}, "", fmt.Errorf("unknown browser %q", name)
	}
	if query == "" && (!list || explicit) {
		return browser{}, "", fmt.Errorf("missing version for %s", name)
	}
	b, err := factory()
	return b, query, err
}

func (b browser) root(cache string) string {
	return filepath.Join(cache, b.name, runtime.GOOS+"-"+runtime.GOARCH)
}

func (b browser) binary(cache, v string) (string, error) {
	if !b.valid(v) {
		return "", fmt.Errorf("invalid %s version %q", b.name, v)
	}
	path, err := readyBinary(b.name+"-"+v, filepath.Join(b.root(cache), v), b.paths)
	if err != nil && b.name == "chrome" {
		// Zinc 0.2 stored Chrome directly under cache/<version>.
		return executable(filepath.Join(cache, v), b.paths)
	}
	return path, err
}

func (b browser) cached(cache string) ([]string, error) {
	roots := []string{b.root(cache)}
	if b.name == "chrome" {
		roots = append(roots, cache)
	}
	found := make(map[string]string)
	for _, root := range roots {
		dirs, err := os.ReadDir(root)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, d := range dirs {
			if !d.IsDir() || !b.valid(d.Name()) {
				continue
			}
			if path, err := b.binary(cache, d.Name()); err == nil {
				found[d.Name()] = path
			}
		}
	}
	return keys(found), nil
}

func keys(entries map[string]string) []string {
	versions := make([]string, 0, len(entries))
	for v := range entries {
		versions = append(versions, v)
	}
	return versions
}

type installed struct{ version, binary string }

func (b browser) ensure(query string, offline bool) (installed, error) {
	cache, err := storage.CacheRoot()
	if err != nil {
		return installed{}, err
	}
	if slices.Contains(b.channels, query) {
		alias := filepath.Join(b.root(cache), "channel-"+query)
		if offline {
			data, err := os.ReadFile(alias)
			if err != nil {
				return installed{}, fmt.Errorf("no cached %s %s channel", b.name, query)
			}
			version := string(data)
			path, err := b.binary(cache, version)
			return installed{version, path}, err
		}
		version, source, err := b.channel(query)
		if err != nil {
			return installed{}, err
		}
		build, err := b.materialize(cache, version, source, false)
		if err != nil {
			return installed{}, err
		}
		if err := os.MkdirAll(b.root(cache), 0755); err != nil {
			return installed{}, err
		}
		return build, storage.WriteAtomic(alias, []byte(version))
	}
	if b.valid(query) {
		if path, err := b.binary(cache, query); err == nil {
			return installed{query, path}, nil
		}
	}
	var versions []string
	var downloads map[string]string
	if offline {
		versions, err = b.cached(cache)
	} else {
		downloads, err = b.releases()
		versions = keys(downloads)
		// ESR is an independent release line. Ordinary online queries track
		// regular releases, while offline queries see every cached build.
		if b.regular != nil && !b.valid(query) {
			versions = slices.DeleteFunc(versions, func(v string) bool { return !b.regular(v) })
		}
	}
	if err != nil {
		return installed{}, err
	}
	version, err := pick(versions, query, b.valid)
	if err != nil {
		return installed{}, fmt.Errorf("%s: %w", b.name, err)
	}
	return b.materialize(cache, version, downloads[version], offline)
}

func (b browser) materialize(cache, version, source string, offline bool) (installed, error) {
	path, err := b.binary(cache, version)
	if err == nil || offline || !b.valid(version) {
		return installed{version, path}, err
	}
	dir := filepath.Join(b.root(cache), version)
	err = publish(b.name+"-"+version, dir, b.paths, func(tmp, dest string) error {
		fmt.Fprintf(os.Stderr, "Downloading %s %s...\n", b.name, version)
		return b.install(version, source, tmp, dest)
	})
	if err != nil {
		return installed{}, err
	}
	path, err = b.binary(cache, version)
	return installed{version, path}, err
}

func cmdInstall(arg string) error {
	if _, ok := localBrowsers[arg]; ok {
		return fmt.Errorf("%s is managed outside Zinc, use zinc run %s", arg, arg)
	}
	b, q, err := selector(arg, false)
	if err != nil {
		return err
	}
	lock, err := cacheLock(false)
	if err != nil {
		return err
	}
	defer lock.Close()
	build, err := b.ensure(q, false)
	if err != nil {
		return err
	}
	fmt.Printf("%s %s installed in %s\n", b.name, build.version, build.binary)
	return nil
}

func cmdRun(arg string, args []string, offline bool) (int, error) {
	if b, ok := localBrowsers[arg]; ok {
		return b.run(arg, args, offline)
	}
	b, q, err := selector(arg, false)
	if err != nil {
		return 1, err
	}
	lock, err := cacheLock(false)
	if err != nil {
		return 1, err
	}
	defer lock.Close()
	build, err := b.ensure(q, offline)
	if err != nil {
		return 1, err
	}
	args, err = profileArgs(b.name, build.version, b.profile, args)
	if err != nil {
		return 1, err
	}
	return execBrowser(build.binary, args, b.env)
}

func cmdList(arg string) error {
	var local []string
	found := false
	for key, b := range localBrowsers {
		// Bare managed names always list the downloadable catalog.
		if key == arg || (managed[arg] == nil && strings.HasPrefix(key, arg+"@")) {
			found = true
			if _, err := b.locate(); err == nil {
				local = append(local, key)
			}
		}
	}
	if found {
		if len(local) == 0 {
			return printPaged("No local installation found\n")
		}
		slices.Sort(local)
		return printPaged(strings.Join(local, "\n") + "\n")
	}
	b, prefix, err := selector(arg, true)
	if err != nil {
		return err
	}
	if slices.Contains(b.channels, prefix) {
		version, _, err := b.channel(prefix)
		if err != nil {
			return err
		}
		return printPaged(version + "\n")
	}
	releases, err := b.releases()
	if err != nil {
		return err
	}
	var versions []string
	for v := range releases {
		if strings.HasPrefix(v, prefix) {
			versions = append(versions, v)
		}
	}
	if len(versions) == 0 {
		return printPaged("No installable versions found\n")
	}
	sortStringsDesc(versions)
	return printPaged(strings.Join(versions, "\n") + "\n")
}
