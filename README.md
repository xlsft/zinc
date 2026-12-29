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

[Choose a version](#usage) · [Use an installed browser](#installed-browsers) · [Run offline](#cache-and-profiles) · [Build from source](#development)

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

```text
zinc install <target>
zinc run [-c | --cache] <target> [args...]
zinc list [prefix | browser[@prefix]]
zinc cache list
zinc cache prune
zinc -v, --version
zinc -h, --help
```

Existing commands still select Chrome. Add a browser name and `@` to choose a browser explicitly.

```sh
zinc install latest
zinc install 149.0.7827.196
zinc run 115 --version
zinc run -c 115 --version
zinc run latest https://example.com
zinc list 115.0.5790

zinc install chrome@stable
zinc run chrome@beta https://example.com
zinc run -c chrome@stable --version

zinc list firefox
zinc list firefox@140
zinc install firefox@esr
zinc run firefox@140 --version
zinc run --cache firefox@esr --version
```

| Browser | Version selection |
| --- | --- |
| Chrome for Testing | `latest` selects the highest available version, which may be Canary. Use `stable`, `beta`, `dev` or `canary` for a channel. Four components select an exact build. Shorter strings such as `115` and `115.0.5790` select the newest matching prefix. |
| Firefox | `latest` and major prefixes select regular releases. Use `stable` or `esr` for the current release in each channel. Specify an exact version such as `140.0`, `140.0.1` or `140.0esr` to pin a build. |

`zinc list` prints newest first and uses `less` in a terminal when available. The Firefox list includes regular and ESR releases.

Put `-c` or `--cache` before the target to prevent Zinc from contacting the network. In that mode `latest` and prefixes search only installed builds, including Firefox ESR. Named channels use the last successful installation or run through that channel. A missing build or unknown channel fails without starting a browser. Browser networking is independent of this flag.

## Installed browsers

```sh
zinc list edge
zinc run edge@system https://example.com
zinc run chromium@system --version
zinc list safari
zinc run safari@system https://example.com
zinc run safari@preview --version
```

Zinc looks in standard application locations on macOS and Windows and on PATH on Linux. Local browsers support `list` and `run` only. Safari and Safari Technology Preview are macOS-only. They accept HTTP(S) URLs or `--version` and use their existing profiles. Zinc hands Safari URLs to macOS and exits.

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
