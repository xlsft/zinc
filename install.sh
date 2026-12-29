#!/usr/bin/env bash
set -euo pipefail

releases=https://github.com/xlsft/zinc/releases
install_dir=${INSTALL_DIR:-"$HOME/.local/bin"}

fail() {
    echo "[zinc-install] $*" >&2
    exit 1
}

case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "Use this installer on macOS or Linux." ;;
esac

case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) fail "Unsupported architecture: $(uname -m)" ;;
esac

if command -v sha256sum >/dev/null; then
    checksum=(sha256sum)
elif command -v shasum >/dev/null; then
    checksum=(shasum -a 256)
else
    fail "Install sha256sum or shasum to verify the release."
fi

# Stage beside the destination so the final rename stays on one filesystem.
mkdir -p "$install_dir"
tmpdir=$(mktemp -d "$install_dir/.zinc-install.XXXXXXXX")
trap 'rm -rf -- "$tmpdir"' EXIT

# Read the version from the checksum file so a new release cannot change
# which archive is downloaded between requests.
curl -fsSL --proto '=https' "$releases/latest/download/SHA256SUMS" -o "$tmpdir/SHA256SUMS"
suffix="_${os}_${arch}.tar.gz"
expected=
while read -r digest name; do
    if [[ "$name" == zinc_*"$suffix" ]]; then
        [[ -z "$expected" ]] || fail "Duplicate checksum for $os/$arch."
        [[ "$digest" =~ ^[0-9a-f]{64}$ ]] || fail "Invalid checksum for $os/$arch."
        archive=$name
        version=${name#zinc_}
        version=${version%"$suffix"}
        [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "Invalid version in SHA256SUMS."
        expected=$digest
    fi
done < "$tmpdir/SHA256SUMS"
[[ -n "$expected" ]] || fail "Missing checksum for $os/$arch."

curl -fsSL --proto '=https' "$releases/download/v$version/$archive" -o "$tmpdir/zinc.tar.gz"
actual=$("${checksum[@]}" < "$tmpdir/zinc.tar.gz")
[[ "${actual%% *}" == "$expected" ]] || fail "Zinc archive failed SHA-256 verification."

tar -xzf "$tmpdir/zinc.tar.gz" -C "$tmpdir" zinc
chmod 755 "$tmpdir/zinc"
[[ ! -d "$install_dir/zinc" ]] || fail "$install_dir/zinc is a directory."
mv -f "$tmpdir/zinc" "$install_dir/zinc"
echo "Installed Zinc $version at $install_dir/zinc"
case ":${PATH}:" in
    *:"$install_dir":*) ;;
    *) echo "Add Zinc to PATH with: export PATH=\"$install_dir:\$PATH\"" ;;
esac
