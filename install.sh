#!/usr/bin/env bash
set -e

REPO_URL="https://github.com/xlsft/zinc"
GO_MIN_VERSION="1.22"

# Default install directory. Override with INSTALL_DIR=/some/path.
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

log() {
    echo "[zinc-install] $*"
}

fail() {
    echo "[zinc-install] error: $*" >&2
    exit 1
}

as_root() {
    if [ "$(id -u)" -eq 0 ]; then
        "$@"
    elif command -v sudo >/dev/null 2>&1; then
        sudo "$@"
    else
        "$@"
    fi
}

ensure_less() {
    if command -v less >/dev/null 2>&1; then
        return
    fi

    log "less not found; trying to install it..."

    if command -v apt-get >/dev/null 2>&1; then
        as_root apt-get update -qq
        as_root apt-get install -y less
    elif command -v apt >/dev/null 2>&1; then
        as_root apt update -qq
        as_root apt install -y less
    elif command -v dnf >/dev/null 2>&1; then
        as_root dnf install -y less
    elif command -v yum >/dev/null 2>&1; then
        as_root yum install -y less
    elif command -v apk >/dev/null 2>&1; then
        as_root apk add --no-cache less
    elif command -v pacman >/dev/null 2>&1; then
        as_root pacman -Sy --noconfirm less
    elif command -v zypper >/dev/null 2>&1; then
        as_root zypper install -y less
    elif command -v brew >/dev/null 2>&1; then
        brew install less
    else
        log "Could not find a package manager to install less."
        log "Install 'less' manually for paged version lists."
    fi
}

detect_platform() {
    local os arch
    os=$(uname -s)
    arch=$(uname -m)

    case "$os" in
        Linux*)     OS=linux ;;
        Darwin*)    OS=darwin ;;
        MINGW*|MSYS*|CYGWIN*) OS=windows ;;
        *)          fail "unsupported OS: $os" ;;
    esac

    case "$arch" in
        x86_64|amd64)   ARCH=amd64 ;;
        arm64|aarch64)  ARCH=arm64 ;;
        i386|i686)      ARCH=386 ;;
        *)              fail "unsupported architecture: $arch" ;;
    esac

    GO_ARCH="$ARCH"
    GO_OS="$OS"

    if [ "$OS" = "windows" ] && [ "$ARCH" = "arm64" ]; then
        fail "Windows arm64 is not supported by this installer"
    fi

    EXE=""
    if [ "$OS" = "windows" ]; then
        EXE=".exe"
    fi
}

version_ge() {
    # Returns 0 if $1 >= $2 (semver major.minor).
    local a b
    a=$(echo "$1" | tr '.' ' ')
    b=$(echo "$2" | tr '.' ' ')
    local am aj bm bj
    am=$(echo "$a" | awk '{print $1}')
    aj=$(echo "$a" | awk '{print $2}')
    bm=$(echo "$b" | awk '{print $1}')
    bj=$(echo "$b" | awk '{print $2}')
    if [ "$am" -gt "$bm" ]; then return 0; fi
    if [ "$am" -lt "$bm" ]; then return 1; fi
    if [ "$aj" -ge "$bj" ]; then return 0; fi
    return 1
}

go_local_version() {
    if command -v go >/dev/null 2>&1; then
        go version | awk '{print $3}' | sed 's/^go//'
    else
        echo ""
    fi
}

fetch_latest_go_version() {
    curl -sL "https://go.dev/VERSION?m=text" | head -n 1 | sed 's/^go//'
}

download_go() {
    local go_version="$1"
    local dest="$2"

    local ext="tar.gz"
    if [ "$GO_OS" = "windows" ]; then
        ext="zip"
    fi

    local archive="go${go_version}.${GO_OS}-${GO_ARCH}.${ext}"
    local url="https://go.dev/dl/${archive}"

    log "Go not found or too old; downloading Go ${go_version} for ${GO_OS}/${GO_ARCH}..."
    curl -fsSL -o "${dest}/${archive}" "$url" || fail "could not download Go from $url"

    if [ "$ext" = "tar.gz" ]; then
        tar -xzf "${dest}/${archive}" -C "$dest" || fail "could not extract Go archive"
    else
        unzip -q "${dest}/${archive}" -d "$dest" || fail "could not extract Go archive"
    fi

    GO_BIN="${dest}/go/bin/go"
    if [ "$GO_OS" = "windows" ]; then
        GO_BIN="${dest}/go/bin/go.exe"
    fi
    [ -x "$GO_BIN" ] || fail "Go binary not found after extraction"
    export GOROOT="${dest}/go"
}

ensure_go() {
    local local_version
    local_version=$(go_local_version)

    if [ -n "$local_version" ] && version_ge "$local_version" "$GO_MIN_VERSION"; then
        log "Using installed Go ${local_version}"
        GO_BIN=$(command -v go)
        return
    fi

    if [ -n "$local_version" ]; then
        log "Installed Go ${local_version} is older than required ${GO_MIN_VERSION}"
    fi

    local tmpdir
    tmpdir=$(mktemp -d)
    trap 'rm -rf "$tmpdir"' EXIT

    local latest
    latest=$(fetch_latest_go_version)
    [ -n "$latest" ] || fail "could not determine latest Go version"

    download_go "$latest" "$tmpdir"
    log "Using downloaded Go ${latest}"
}

install_source() {
    local tmpdir src_dir
    tmpdir=$(mktemp -d)
    trap 'rm -rf "$tmpdir"' EXIT

    local archive="zinc-main.tar.gz"
    local url="${REPO_URL}/archive/refs/heads/main.tar.gz"

    log "Downloading source from ${url}..."
    curl -fsSL -o "${tmpdir}/${archive}" "$url" || fail "could not download source"
    tar -xzf "${tmpdir}/${archive}" -C "$tmpdir" || fail "could not extract source"

    src_dir="${tmpdir}/zinc-main"
    [ -d "$src_dir" ] || fail "source directory not found after extraction"

    log "Building zinc for ${GO_OS}/${GO_ARCH}..."
    (
        cd "$src_dir"
        "$GO_BIN" build -o "${tmpdir}/zinc${EXE}" .
    ) || fail "build failed"

    [ -f "${tmpdir}/zinc${EXE}" ] || fail "built binary not found"

    mkdir -p "$INSTALL_DIR" || fail "cannot create install directory $INSTALL_DIR"
    cp "${tmpdir}/zinc${EXE}" "${INSTALL_DIR}/zinc${EXE}" || fail "cannot install binary"
    chmod +x "${INSTALL_DIR}/zinc${EXE}" || true
}

main() {
    detect_platform
    log "Installing zinc for ${OS}/${ARCH} into ${INSTALL_DIR}"

    ensure_less
    ensure_go
    install_source

    log "zinc installed to ${INSTALL_DIR}/zinc${EXE}"

    case ":${PATH}:" in
        *:"$INSTALL_DIR":*)
            log "Run: zinc --help"
            ;;
        *)
            log "Warning: ${INSTALL_DIR} is not in your PATH."
            log "Add it with: export PATH=\"${INSTALL_DIR}:\$PATH\""
            ;;
    esac
}

main
