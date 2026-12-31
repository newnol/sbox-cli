#!/bin/sh
set -eu

repo=https://github.com/newnol/sbox-cli
version=${SBXH_VERSION:-}
dest=${SBXH_INSTALL_DIR:-$HOME/.local/bin}
fail() { printf '%s\n' "sbxh installer: $*" >&2; exit 1; }
command -v curl >/dev/null 2>&1 || fail 'curl is required'
case "$(uname -s)" in Darwin) os=darwin;; Linux) os=linux;; *) fail 'unsupported OS; use install.ps1 on Windows';; esac
case "$(uname -m)" in x86_64|amd64) arch=amd64;; aarch64|arm64) arch=arm64;; *) fail 'unsupported architecture';; esac
fetch() { curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 "$@"; }
if [ -z "$version" ]; then
  url=$(fetch -o /dev/null -w '%{url_effective}' "$repo/releases/latest")
  version=${url##*/}
fi
printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail 'invalid or unavailable release version'
asset=sbxh-$os-$arch
base=$repo/releases/download/$version
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
fetch -o "$tmp/$asset" "$base/$asset"
fetch -o "$tmp/SHA256SUMS" "$base/SHA256SUMS"
expected=$(awk -v file="$asset" '$2 == file {print $1}' "$tmp/SHA256SUMS")
printf '%s\n' "$expected" | grep -Eq '^[0-9a-fA-F]{64}$' || fail 'missing or invalid checksum'
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$asset" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
else fail 'sha256sum or shasum is required'; fi
[ "$actual" = "$expected" ] || fail 'SHA-256 mismatch; refusing installation'
mkdir -p "$dest"
stage=$(mktemp "$dest/.sbxh.XXXXXX")
trap 'rm -rf "$tmp"; rm -f "$stage"' EXIT HUP INT TERM
cp "$tmp/$asset" "$stage"
chmod 755 "$stage"
mv -f "$stage" "$dest/sbxh"
"$dest/sbxh" --version
printf 'Installed to %s\n' "$dest/sbxh"
case ":$PATH:" in *":$dest:"*) ;; *)
  if [ "$dest" = "$HOME/.local/bin" ]; then
    case "${SHELL:-}" in */zsh) profile=$HOME/.zshrc;; */bash) profile=$HOME/.bashrc;; *) profile=$HOME/.profile;; esac
    line='export PATH="$HOME/.local/bin:$PATH"'
    if ! grep -Fqx "$line" "$profile" 2>/dev/null; then printf '\n%s\n' "$line" >> "$profile"; fi
    printf '%s\n' 'Restart your terminal, or run: export PATH="$HOME/.local/bin:$PATH"'
  else printf 'Add %s to your PATH.\n' "$dest"; fi
;; esac
