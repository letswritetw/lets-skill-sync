#!/bin/sh
# Install lss on macOS or Linux:
#   curl -fsSL https://raw.githubusercontent.com/letswritetw/lets-skill-sync/main/install.sh | sh
# Options (environment variables):
#   LSS_VERSION   a release tag such as v0.1.0 (default: latest)
#   INSTALL_DIR   where to put the binary (default: ~/.local/bin)
set -eu

REPO="letswritetw/lets-skill-sync"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${LSS_VERSION:-latest}"

say() { printf '%s\n' "$*"; }
fail() { say "error: $*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail "unsupported system $(uname -s); on Windows use install.ps1" ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) fail "unsupported CPU $(uname -m)" ;;
esac
asset="lss_${os}_${arch}.tar.gz"

command -v git >/dev/null 2>&1 || say "note: lss needs git. macOS: run 'xcode-select --install'. Linux: install git with your package manager."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

if [ -n "${LSS_DOWNLOAD_BASE:-}" ]; then
  base="$LSS_DOWNLOAD_BASE"                       # for testing a local build
elif [ "$VERSION" = latest ]; then
  base="https://github.com/$REPO/releases/latest/download"
else
  base="https://github.com/$REPO/releases/download/$VERSION"
fi

say "Downloading $asset ..."
if ! curl -fsSL "$base/$asset" -o "$tmp/$asset" || ! curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"; then
  # Private repository: fall back to the GitHub CLI, which carries your login.
  if command -v gh >/dev/null 2>&1; then
    say "Direct download failed; trying the GitHub CLI (gh) ..."
    tag=""; [ "$VERSION" != latest ] && tag="$VERSION"
    gh release download $tag --repo "$REPO" --pattern "$asset" --pattern checksums.txt --dir "$tmp" --clobber \
      || fail "could not download the release (is 'gh auth login' done?)"
  else
    fail "could not download $base/$asset. If the repository is private, install the GitHub CLI, run 'gh auth login', then run this again."
  fi
fi

expected="$(grep " $asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
if command -v sha256sum >/dev/null 2>&1; then actual="$(sha256sum "$tmp/$asset" | cut -d' ' -f1)"
else actual="$(shasum -a 256 "$tmp/$asset" | cut -d' ' -f1)"; fi
[ -n "$expected" ] && [ "$expected" = "$actual" ] || fail "checksum mismatch for $asset"

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$INSTALL_DIR"
install -m 0755 "$tmp/lss" "$INSTALL_DIR/lss"
say "Installed $("$INSTALL_DIR/lss" version) to $INSTALL_DIR/lss"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    line="export PATH=\"$INSTALL_DIR:\$PATH\""
    case "${SHELL:-}" in
      */zsh) rc="$HOME/.zprofile" ;;
      */bash) rc="$HOME/.bashrc"; [ "$os" = darwin ] && rc="$HOME/.bash_profile" ;;
      *) rc="$HOME/.profile" ;;
    esac
    if ! grep -qsF "$line" "$rc"; then
      printf '\n# added by the lss installer\n%s\n' "$line" >> "$rc"
      say "Added $INSTALL_DIR to PATH in $rc (open a new terminal to use it)."
    fi
    ;;
esac
say ""
say "Done. Run 'lss' to open the interface, or 'lss help' for commands."
