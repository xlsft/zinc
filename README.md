<img src="docs/assets/banner.svg" alt="@xlsft/zinc — Chrome, Chromium, Firefox, Edge and Safari · Go / macOS / Linux / Windows" width="100%">

[![Latest release](https://img.shields.io/github/v/release/xlsft/zinc?label=Zinc&color=2b7fff)](https://github.com/xlsft/zinc/releases/latest)
[![CI](https://github.com/xlsft/zinc/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/xlsft/zinc/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/xlsft/zinc?logo=go&logoColor=white&color=087990)](go.mod)
[![Homebrew](https://img.shields.io/badge/Homebrew-xlsft%2Ftap-e9ad48?logo=homebrew&logoColor=white)](https://github.com/xlsft/homebrew-tap)

**Zinc** is a CLI for testing sites across browser versions. Launch a specific build, measure page speed, check accessibility and capture screenshots in Chrome and Firefox. You can also launch installed Chrome, Chromium, Edge and Safari.

## Quick start

**1. Install Zinc** with [Homebrew](#homebrew-on-macos) on macOS, [curl](#curl-on-macos-and-linux) on macOS or Linux, or [PowerShell](#powershell-on-windows-x64) on Windows.

**2. Check a page.** Replace the URL with your app’s address. Zinc downloads Chrome Stable on the first run and prints load times, request counts, transfer sizes and errors.

```sh
zinc check https://example.com
```

**3. Open a report.** Compare desktop and mobile measurements, accessibility findings and screenshots in one offline HTML file.

```sh
zinc report https://example.com --open
```

The report is saved in `zinc-report/index.html`. For another run, choose a new directory with `-o second-run`.

**4. Test in two browsers.** Run each command in its own terminal. On Windows, Firefox requires 7-Zip with `7z` on your `PATH`.

```sh
zinc run chrome@stable https://example.com
zinc run firefox@stable https://example.com
```

Zinc reuses downloaded builds. Each browser version has its own profile for `zinc run`. Page diagnostics use temporary profiles.

[Page diagnostics](#page-diagnostics) · [Commands](#usage) · [Choose a version](#choose-a-version) · [Use an installed browser](#installed-browsers) · [Run offline](#run-offline) · [Embed in Go](#embed-zinc-in-go) · [Build from source](#build-from-source)

## Installation

Choose one installer. Each verifies the SHA-256 checksum of the [Zinc release](https://github.com/xlsft/zinc/releases).

### Homebrew on macOS

```sh
brew install --cask xlsft/tap/zinc
```

### curl on macOS and Linux

```sh
curl -fsSL https://raw.githubusercontent.com/xlsft/zinc/main/install.sh | bash
```

The script installs Zinc in `~/.local/bin`. If your shell can’t find `zinc`, add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile and reopen the terminal. For a custom directory, replace `| bash` with `| INSTALL_DIR=/your/bin bash`.

### PowerShell on Windows x64

```powershell
irm https://raw.githubusercontent.com/xlsft/zinc/main/install.ps1 | iex
```

The script adds `%LOCALAPPDATA%\Programs\Zinc\bin` to your user `PATH` and the current PowerShell session. If you set `$env:INSTALL_DIR` first, the script installs there and updates `PATH` only for this session.

### Verify and update

Run `zinc --version` to check your installation. Page diagnostics require [Zinc 0.4.0](https://github.com/xlsft/zinc/releases/tag/v0.4.0) or later.

For Homebrew, update the tap and upgrade the cask.

```sh
brew update
brew upgrade --cask xlsft/tap/zinc
```

For curl or PowerShell, repeat the install command with the same destination. If your shell reports an older version, check which binary it runs with `command -v zinc` or `Get-Command zinc`.

## Page diagnostics

Start your app and replace `localhost:3000` with its address. Zinc launches Chrome Stable in a temporary profile by default.

```sh
zinc check localhost:3000
zinc a11y localhost:3000 --fail-on serious
zinc snap localhost:3000 --full -o home.png
```

| Task | Command |
| --- | --- |
| Check load times, page weight and errors | `zinc check localhost:3000 --json` |
| List accessibility violations and affected elements | `zinc a11y localhost:3000 --json -o axe.json` |
| Capture one element in Firefox | `zinc snap localhost:3000 --browser firefox@esr --selector "main"` |
| Measure Web Vitals while interacting with the page | `zinc vitals localhost:3000 --interactive` |
| Inspect requests and console output | `zinc inspect localhost:3000 --network --console` |
| Compare browsers | `zinc compare localhost:3000 --browsers chrome@stable,firefox@esr` |
| Compare desktop and mobile measurements offline | `zinc report localhost:3000 --open` |

For a full Lighthouse audit, install the optional runner once with Node.js 22.19+ and npm.

```sh
zinc lighthouse install
zinc lighthouse localhost:3000 --mobile --json -o lighthouse.json
zinc report localhost:3000 --lighthouse --open
```

For a public URL, add `--field` to request 28 days of real-user data. Zinc uses PageSpeed Insights without a key or the CrUX API when you set `CRUX_API_KEY`. `report` and `vitals` share successful field measurements for 24 hours. If Google’s quota runs out, Zinc warns you and continues locally.

```sh
zinc report https://example.com --field
zinc vitals https://example.com --field --mobile
```

See [report options and files](docs/audits.md#reports).

[Explore all audit commands](docs/audits.md) · [Screenshots](docs/audits.md#screenshots) · [CI budgets](docs/audits.md#ci-budgets) · [CrUX field data](docs/audits.md#web-vitals)

## Supported platforms

| Platform | Zinc builds | Browser requirements |
| --- | --- | --- |
| macOS | Apple Silicon, Intel | Safari and Safari Technology Preview are macOS-only. |
| Linux | x64, ARM64 | Install the browser’s runtime libraries. ARM64 requires Chrome for Testing 153.0.8001.0+ or Firefox 136+. |
| Windows | x64 | Firefox requires 7-Zip with `7z` on `PATH`. |

Zinc downloads Firefox in English (en-US) and verifies each download against Mozilla’s SHA-512 checksum. The minimum version is 115 on all platforms except Linux ARM64.

## Usage

Run `zinc --help` for a quick start and the command list. Append `--help` or `-h` to a command for examples, options and defaults.

```sh
zinc run --help
zinc check -h
zinc cache prune --help
```

Only help uses color in supported terminals. Set `NO_COLOR=1` to turn it off. Piped and redirected help is always plain text.

A target combines a browser with a version or channel, such as `firefox@140` or `chrome@beta`. **Chrome for Testing is the default.** `zinc run 155` and `zinc run chrome@155` launch the same build.

| Command | What it does |
| --- | --- |
| `zinc list` | List available Chrome builds for your platform, newest first. |
| `zinc list firefox` | List Firefox releases, including Extended Support Releases (ESR). |
| `zinc install <target>` | Download a build without launching it and print its executable path. |
| `zinc run <target> [args...]` | Download the build if needed, then launch it with the supplied browser arguments. |
| `zinc run -c <target> [args...]` | Run a cached build. `-c` is short for `--cache`. |
| `zinc cache list` | Show downloaded builds. |
| `zinc cache prune` | Delete downloaded builds and cached field data. Keep browser profiles. |
| `zinc --help`, `zinc --version` | Show CLI help or the Zinc version. Short forms are `-h` and `-v`. |

### Choose a version

| Goal | Chrome for Testing | Firefox |
| --- | --- | --- |
| Follow a channel | `chrome@stable`, `chrome@beta`, `chrome@dev`, `chrome@canary` | `firefox@stable`, `firefox@esr` |
| Get the highest available version | `chrome@latest` (may be Canary) | `firefox@latest` (regular releases) |
| Get the newest match for a prefix | `chrome@155`, `chrome@155.0.8059` | `firefox@140` (regular releases) |
| Pin an exact build | `chrome@155.0.8059.84` | `firefox@140.0`, `firefox@140.0.1`, `firefox@140.0esr` |

For Firefox, `140.0` pins the initial release, while `140` picks up patches. Run `zinc list firefox@140` to see both regular and ESR builds in that series.

### Reproduce a bug on a specific build

Find the builds available for your platform. If the list opens in `less`, press `q` to exit.

```sh
zinc list 155.0.8059
```

Copy a full version from the output and open your app in that build.

```sh
zinc run 155.0.8059.84 http://localhost:3000
```

To check which build a channel resolves to without downloading the browser, run `zinc list chrome@stable` or `zinc list firefox@esr`. Zinc caches the version catalogs for one hour.

### Pass flags to the browser

Put Zinc options before the target and browser options after it. This command prints the page’s HTML without opening a window.

```sh
zinc run chrome@stable --headless --dump-dom https://example.com
```

## Installed browsers

Zinc can launch browsers you installed separately. Use `list` to see what Zinc detects, then pass a target from the output to `run`.

```sh
zinc list edge
zinc run edge@system https://example.com
```

| Browser | Detect | Launch target |
| --- | --- | --- |
| Google Chrome | `zinc list chrome@system` | `chrome@system` |
| Chromium | `zinc list chromium` | `chromium@system` |
| Microsoft Edge | `zinc list edge` | `edge@system` |
| Safari and Safari Technology Preview | `zinc list safari` | `safari@system`, `safari@preview` |

If you see `No local installation found`, check the standard application folders on macOS and Windows or your `PATH` on Linux. Omit `--cache` for system browsers. To audit a page with an installed Chrome, Chromium or Edge, pass its target to `--browser`. Safari and Safari Technology Preview support `list` and `run` only.

```sh
zinc check https://example.com --browser chrome@system
```

Safari accepts HTTP(S) URLs or `--version`. Zinc hands the URLs to macOS and exits. To check the version of Safari Technology Preview, run `zinc run safari@preview --version`.

## Cache and profiles

### Run offline

Download a browser while connected, then use `--cache` to launch it without checking for updates. For example, prepare Firefox ESR for a local app.

```sh
zinc install firefox@esr
zinc cache list
zinc run --cache firefox@esr http://localhost:3000
```

`--cache` stops Zinc from making network requests. The browser controls its own network access.

- **Channels** such as `firefox@esr` use the last build installed or run through that channel.
- **Prefixes and `latest`** select the newest matching cached build, including Firefox ESR.
- **Exact versions** must be present in `zinc cache list`. Copy a line directly into `zinc run -c <target>`. Chrome entries are plain version numbers.

If no build matches, run `zinc install <target>` online first.

### Keep sessions separate

Chrome and Firefox reuse a profile for each browser version in `~/.zinc/profiles/<browser>/<version>/`. Zinc creates a separate profile for each of Edge and Chromium. Safari uses your existing profile.

To run two instances of the same build in parallel, give each a different profile directory. Use `--user-data-dir=PATH` for Chrome, Edge or Chromium and `--profile PATH` for Firefox.

### Free up disk space

`zinc cache list` shows the downloaded builds in `~/.zinc/cache/`. Run `zinc cache prune` to remove **all downloaded builds, saved channel selections and cached field measurements**. Your profiles and system browsers stay in place.

If Zinc reports `cache in use`, wait for downloads to finish and close browsers launched from the cache. Ctrl+C forwards the interrupt on Unix and stops the browser process on Windows.

## Embed Zinc in Go

Import `github.com/xlsft/zinc` from a Go 1.22+ application. The library starts the browser directly and returns typed results or image bytes. It shares the CLI browser cache in `~/.zinc`. You can use the library without installing the Zinc executable.

For the source version on the default branch, run `go get github.com/xlsft/zinc@main`. Commit the resolved version in your application's `go.mod` and `go.sum`.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/xlsft/zinc"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	m, err := zinc.Check(ctx, "https://example.com", zinc.Options{
		Browser: "chrome@stable",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s: %d requests, %d bytes\n", m.URL, m.Requests, m.Bytes)
}
```

| Call | Result |
| --- | --- |
| `zinc.List(ctx, "firefox@140")` | Matching browser versions |
| `zinc.Install(ctx, "firefox@esr")` | Browser name, exact version and executable path |
| `zinc.Cached()` | Targets available in the local browser cache |
| `zinc.Check(ctx, url, opts)` | Page timings, transfer sizes, request and error counts |
| `zinc.Screenshot(ctx, url, zinc.ScreenshotOptions{Options: opts, Full: true})` | Encoded image bytes, PNG by default |
| `zinc.Accessibility(ctx, url, opts, "main")` | axe-core findings for one selector. Pass `""` for the whole document. |

Each page call opens a fresh browser profile. Zero-value `zinc.Options{}` selects Chrome Stable, a 1440 × 900 viewport, a 300 ms settling delay and a one-minute session timeout. Use a context deadline to include download time. To use an installed Chrome, set `Browser: "chrome@system"`. To require a previously downloaded build, use `Cached: true` with a managed target. Accessibility checks download a verified copy of axe-core on first use.

The [Go API](zinc.go) returns errors to the caller. CLI-specific features such as exit codes for budgets, clipboard output, Lighthouse and HTML reports remain available through the [commands](docs/audits.md).

## Development

See [Architecture](docs/architecture.md) for package boundaries, browser lifetimes and integration tests.

### Build from source

Use Go 1.22 or later and Git. From the repository root, `go build ./cmd/zinc` creates `zinc` on macOS and Linux or `zinc.exe` on Windows.

```sh
git clone https://github.com/xlsft/zinc.git
cd zinc
go build ./cmd/zinc
./zinc --help
```

Use `./zinc` in place of `zinc` in the examples to run this build. In PowerShell, run `.\zinc.exe --help` to check the local build.

### Tests and lint

Run these checks before opening a pull request. The race detector requires a C compiler. `gofmt -l .` prints files that need formatting.

```sh
go test -race -cover ./...
go vet ./...
gofmt -l .
```

[CI](.github/workflows/ci.yml) also runs Staticcheck and ShellCheck. On pushes to `main` and pull requests ready for review, it installs Chrome Stable and Firefox ESR on Linux, macOS and Windows. [Installer tests](.github/workflows/installers.yml) cover the Bash and PowerShell scripts.

## Contributing

[Report a bug](https://github.com/xlsft/zinc/issues/new?template=bug.yml) · [Request a feature](https://github.com/xlsft/zinc/issues/new?template=feature.yml) · [Improve the docs](https://github.com/xlsft/zinc/issues/new?template=docs.yml)

For a code change, include a reproducible command, a test for the new behavior and the platforms you checked. Use small, focused commits. Remove private URLs, credentials and cookies from logs and screenshots before sharing them.
