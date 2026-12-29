#!/usr/bin/env bash
set -euo pipefail

root=$(mktemp -d)
trap 'rm -rf -- "$root"' EXIT
export INSTALL_DIR="$root/Zinc bin"
bash install.sh
bash install.sh
[[ $("$INSTALL_DIR/zinc" --version) =~ ^zinc\ [0-9]+\.[0-9]+\.[0-9]+$ ]]
cp "$INSTALL_DIR/zinc" "$root/original"

# Reject corrupt input before touching the previous installation.
mkdir "$root/mock"
cat >"$root/mock/curl" <<'CURL'
#!/usr/bin/env bash
case "$4" in
    */SHA256SUMS)
        for os in darwin linux; do
            for arch in amd64 arm64; do
                printf '%064d  zinc_0.0.1_%s_%s.tar.gz\n' 0 "$os" "$arch"
            done
        done > "$6"
        ;;
    *) echo corrupt > "$6" ;;
esac
CURL
chmod +x "$root/mock/curl"
if PATH="$root/mock:$PATH" bash install.sh 2>"$root/error"; then
    echo "Accepted an invalid checksum" >&2
    exit 1
fi
grep -q 'failed SHA-256 verification' "$root/error"
cmp "$root/original" "$INSTALL_DIR/zinc"
[[ -z "$(find "$INSTALL_DIR" -name '.zinc-install.*')" ]]
