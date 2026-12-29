<img src="docs/assets/banner.svg" alt="@xlsft/zinc — Chrome, Chromium, Firefox, Edge and Safari · Go / macOS / Linux / Windows" width="100%">

**Zinc** is a CLI for testing a site across browser versions. Run a specific Chrome for Testing or Firefox build with its own profile, or open the same page in an installed Chromium, Edge or Safari.

## Quick start

[Install Zinc](#installation), then open a page in Chrome Stable.

```sh
zinc run chrome@stable https://example.com
```

Zinc downloads the browser on the first run and reuses the build until the channel changes. Replace the URL with your app’s address. To compare the same page in Firefox, run this in a second terminal.

```sh
zinc run firefox@stable https://example.com
```

On Windows, Firefox requires 7-Zip with `7z` on your `PATH`.

[Choose a version](#choose-a-version) · [Use an installed browser](#installed-browsers) · [Run offline](#cache-and-profiles) · [Build from source](#development)

## Installation

Choose one installer. Each verifies the SHA-256 checksum of the [Zinc release](https://github.com/xlsft/zinc/releases).

### macOS · Homebrew

```sh
brew install --cask xlsft/tap/zinc
```

### macOS and Linux · curl

```sh
curl -fsSL https://raw.githubusercontent.com/xlsft/zinc/main/install.sh | bash
```

The script installs Zinc in `~/.local/bin`. If your shell can’t find `zinc`, add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile and reopen the terminal. For a custom directory, replace `| bash` with `| INSTALL_DIR=/your/bin bash`.

### Windows x64 · PowerShell

```powershell
irm https://raw.githubusercontent.com/xlsft/zinc/main/install.ps1 | iex
```

The script adds `%LOCALAPPDATA%\Programs\Zinc\bin` to your user `PATH` and the current PowerShell session. If you set `$env:INSTALL_DIR` first, the script installs there and updates `PATH` only for this session.

### Verify and update

Run `zinc --version` to check the installation. To update, run `brew upgrade --cask xlsft/tap/zinc` or repeat the curl or PowerShell command you used to install Zinc.

## Supported platforms

| Platform | Zinc builds | Browser requirements |
| --- | --- | --- |
| macOS | Apple Silicon, Intel | Safari and Safari Technology Preview are macOS-only. |
| Linux | x64, ARM64 | Install the browser’s runtime libraries. ARM64 requires Chrome for Testing 153.0.8001.0+ or Firefox 136+. |
| Windows | x64 | Firefox requires 7-Zip with `7z` on `PATH`. |

Zinc downloads Firefox in English (en-US) starting with version 115, subject to the Linux ARM64 minimum above.

## Usage

**Chrome for Testing is the default browser.** `zinc run 155` is shorthand for `zinc run chrome@155`. For Firefox, use `firefox@<version>` or `firefox@<channel>`.

| Command | What it does |
| --- | --- |
| `zinc list` | List available Chrome builds for your platform, newest first. |
| `zinc list firefox` | List Firefox releases, including Extended Support Releases (ESR). |
| `zinc install <target>` | Download a build without launching it and print its executable path. |
| `zinc run <target> [args...]` | Download the build if needed, then launch it with the supplied browser arguments. |
| `zinc run -c <target> [args...]` | Run a cached build. `-c` is short for `--cache`. |
| `zinc cache list` | Show downloaded builds. |
| `zinc cache prune` | Delete all downloaded builds and keep their profiles. |
| `zinc --help`, `zinc --version` | Show CLI help or the Zinc version. Short forms are `-h` and `-v`. |

### Choose a version

| Goal | Chrome for Testing | Firefox |
| --- | --- | --- |
| Follow a channel | `chrome@stable`, `chrome@beta`, `chrome@dev`, `chrome@canary` | `firefox@stable`, `firefox@esr` |
| Get the highest available version | `chrome@latest` (may be Canary) | `firefox@latest` (regular releases) |
| Get the newest match for a prefix | `chrome@155`, `chrome@155.0.8059` | `firefox@140` (regular releases) |
| Pin an exact build | `chrome@155.0.8059.84` | `firefox@140.0`, `firefox@140.0.1`, `firefox@140.0esr` |

Use `stable` for the current stable Chrome release. Use a full version to reproduce a bug on the same build across machines. For Firefox, `140.0` selects that exact release, while `140` can pick up patches.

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
| Chromium | `zinc list chromium` | `chromium@system` |
| Microsoft Edge | `zinc list edge` | `edge@system` |
| Safari and Safari Technology Preview | `zinc list safari` | `safari@system`, `safari@preview` |

If you see `No local installation found`, check the standard application folders on macOS and Windows or your `PATH` on Linux. These browsers support only `list` and `run`. Omit `--cache` when launching them.

Safari accepts HTTP(S) URLs or `--version`. Zinc hands the URLs to macOS and exits. To check the version of Safari Technology Preview, run `zinc run safari@preview --version`.

## Cache and profiles

- New downloads live under `~/.zinc/cache/<browser>/<os>-<arch>/<version>/`. Zinc also reads existing Chrome installs from `~/.zinc/cache/<version>/`.
- Catalogs under `~/.zinc/` refresh after one hour. Firefox downloads are checked against Mozilla's SHA-512 sums.
- Chrome and Firefox use separate profiles under `~/.zinc/profiles/<browser>/<version>/`. Pass `--user-data-dir=PATH` for Chrome or `--profile PATH` for Firefox to use your own. For parallel runs of the same version, supply distinct directories.
- `zinc cache list` keeps bare Chrome versions and prefixes Firefox entries with `firefox@`. `zinc cache prune` removes all downloaded builds and channel selections while preserving profiles and system installations. It refuses to run while Zinc is installing or running a managed browser.
- Ctrl+C forwards the interrupt to the launched process on Unix and stops it on Windows. Cached builds remain installed.

## Development

### Build from source

```bash
git clone https://github.com/xlsft/zinc.git
cd zinc
go build -o zinc .
```

### Tests and lint

```sh
go test -race -cover ./...
go vet ./...
gofmt -l .
```

CI also runs Staticcheck and ShellCheck. Ready pull requests and pushes to main test real Chrome Stable and Firefox ESR installations on Linux, macOS and Windows.
