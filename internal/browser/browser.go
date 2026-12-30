package browser

import (
	"context"
	"fmt"
	"io"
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
	channel  func(context.Context, Manager, string) (version, source string, err error)
	paths    []string
	valid    func(version string) bool
	releases func(context.Context, Manager) (map[string]string, error) // exact version -> platform download
	install  func(ctx context.Context, m Manager, version, source, tmp, dest string) error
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

func (b browser) ensure(ctx context.Context, m Manager, query string, offline bool) (installed, error) {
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
		version, source, err := b.channel(ctx, m, query)
		if err != nil {
			return installed{}, err
		}
		build, err := b.materialize(ctx, m, cache, version, source, false)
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
		downloads, err = b.releases(ctx, m)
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
	return b.materialize(ctx, m, cache, version, downloads[version], offline)
}

func (b browser) materialize(ctx context.Context, m Manager, cache, version, source string, offline bool) (installed, error) {
	path, err := b.binary(cache, version)
	if err == nil || offline || !b.valid(version) {
		return installed{version, path}, err
	}
	dir := filepath.Join(b.root(cache), version)
	prepared := false
	err = publish(ctx, b.name+"-"+version, dir, b.paths, func(tmp, dest string) error {
		prepared = true
		fmt.Fprintf(m.log(), "Downloading %s %s...\n", b.name, version)
		if err := b.install(ctx, m, version, source, tmp, dest); err != nil {
			return err
		}
		return ctx.Err()
	})
	if err != nil {
		return installed{}, err
	}
	if prepared {
		fmt.Fprintln(m.log(), "Installed in", dir)
	}
	path, err = b.binary(cache, version)
	return installed{version, path}, err
}

// Manager controls download diagnostics. A zero Manager is silent.
type Manager struct {
	Log      io.Writer
	Progress bool
}

func (m Manager) log() io.Writer {
	if m.Log != nil {
		return m.Log
	}
	return io.Discard
}

// Build identifies a resolved browser.
type Build struct {
	Name, Version, Path string
}

func isLocal(target string) bool {
	_, ok := localBrowsers[target]
	return ok
}

// WithBuild holds the shared cache lock for the entire lifetime of a managed
// browser, including use by the caller. System browsers need no cache lock.
func (m Manager) WithBuild(ctx context.Context, target string, offline bool, use func(Build) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b, ok := localBrowsers[target]; ok {
		if b.safari || offline {
			return fmt.Errorf("audits require Chrome, Firefox, or a local Edge or Chromium without --cache")
		}
		path, err := b.locate()
		if err != nil {
			return err
		}
		return use(Build{strings.SplitN(target, "@", 2)[0], "system", path})
	}
	b, q, err := selector(target, false)
	if err != nil {
		return err
	}
	return m.withManaged(ctx, b, q, offline, use)
}

func (m Manager) withManaged(ctx context.Context, b browser, q string, offline bool, use func(Build) error) error {
	lock, err := cacheLock(ctx, false)
	if err != nil {
		return err
	}
	defer lock.Close()
	build, err := b.ensure(ctx, m, q, offline)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return use(Build{b.name, build.version, build.binary})
}

func (m Manager) Install(ctx context.Context, target string) (Build, error) {
	if isLocal(target) {
		return Build{}, fmt.Errorf("%s is managed outside Zinc, use zinc run %s", target, target)
	}
	var build Build
	err := m.WithBuild(ctx, target, false, func(b Build) error { build = b; return nil })
	return build, err
}

type Launch func(binary string, args, env []string) (int, error)

func (m Manager) Run(ctx context.Context, target string, args []string, offline bool, launch Launch) (int, error) {
	if b, ok := localBrowsers[target]; ok {
		return b.run(target, args, offline, launch)
	}
	b, q, err := selector(target, false)
	if err != nil {
		return 1, err
	}
	code := 1
	err = m.withManaged(ctx, b, q, offline, func(build Build) error {
		flags, err := profileArgs(build.Name, build.Version, b.profile, args)
		if err != nil {
			return err
		}
		code, err = launch(build.Path, flags, b.env)
		return err
	})
	return code, err
}

func localMatch(key, arg string) bool {
	return key == arg || (managed[arg] == nil && strings.HasPrefix(key, arg+"@"))
}

func IsLocalQuery(arg string) bool {
	for key := range localBrowsers {
		if localMatch(key, arg) {
			return true
		}
	}
	return false
}

func (m Manager) List(ctx context.Context, arg string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var local []string
	found := false
	for key, b := range localBrowsers {
		// Bare managed names always list the downloadable catalog.
		if localMatch(key, arg) {
			found = true
			if _, err := b.locate(); err == nil {
				local = append(local, key)
			}
		}
	}
	if found {
		if len(local) == 0 {
			return nil, nil
		}
		slices.Sort(local)
		return local, nil
	}
	b, prefix, err := selector(arg, true)
	if err != nil {
		return nil, err
	}
	if slices.Contains(b.channels, prefix) {
		version, _, err := b.channel(ctx, m, prefix)
		if err != nil {
			return nil, err
		}
		return []string{version}, nil
	}
	releases, err := b.releases(ctx, m)
	if err != nil {
		return nil, err
	}
	var versions []string
	for v := range releases {
		if strings.HasPrefix(v, prefix) {
			versions = append(versions, v)
		}
	}
	if len(versions) == 0 {
		return nil, nil
	}
	sortStringsDesc(versions)
	return versions, nil
}
