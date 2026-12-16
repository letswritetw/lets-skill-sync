#!/bin/sh
# Build lss.pkg (an Installer wizard) on macOS.
# Usage: packaging/macos/build-pkg.sh <version> <arm64 binary> <amd64 binary> <output.pkg>
# Installs a universal binary to /usr/local/bin/lss (already on PATH) and
# "Let's Skills Sync.app" in /Applications, which opens the interface in the
# browser without a Terminal window (lss ui --background).
# With LSS_SIGN_APP and LSS_SIGN_INSTALLER set (see signing.sh), the programs
# and the package are signed with those Developer ID identities.
set -eu
VERSION="${1#v}"; ARM="$2"; AMD="$3"; OUT="$4"
case "$VERSION" in [0-9]*) ;; *) VERSION="0.0.0" ;; esac
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
root="$work/root"

mkdir -p "$root/usr/local/bin"
lipo -create -output "$root/usr/local/bin/lss" "$ARM" "$AMD"
chmod 755 "$root/usr/local/bin/lss"
sign() { [ -z "${LSS_SIGN_APP:-}" ] || "$here/signing.sh" sign "$@"; }
sign "$root/usr/local/bin/lss"

app="$root/Applications/Let's Skills Sync.app/Contents"
mkdir -p "$app/MacOS" "$app/Resources"
cc -O2 -arch arm64 -arch x86_64 -mmacosx-version-min=11.0 -o "$app/MacOS/launcher" "$here/launcher.c"
cp "$here/../icons/lss.icns" "$app/Resources/AppIcon.icns"
sed "s/@VERSION@/$VERSION/g" "$here/Info.plist" > "$app/Info.plist"
sign "$app/MacOS/launcher"
sign "$root/Applications/Let's Skills Sync.app"

# Keep the app where we put it even if another copy exists elsewhere.
pkgbuild --analyze --root "$root" "$work/components.plist"
n=0
while plutil -extract "$n" xml1 -o /dev/null "$work/components.plist" 2>/dev/null; do
  plutil -replace "$n.BundleIsRelocatable" -bool NO "$work/components.plist"
  n=$((n + 1))
done

# Up to v0.3.0 the app was called "Lets Skill Sync"; remove that copy.
mkdir -p "$work/scripts"
cat > "$work/scripts/postinstall" <<'SH'
#!/bin/sh
rm -rf "/Applications/Lets Skill Sync.app"
exit 0
SH
chmod 755 "$work/scripts/postinstall"

pkgbuild --root "$root" --component-plist "$work/components.plist" --scripts "$work/scripts" \
  --identifier tw.letswrite.lss --version "$VERSION" --install-location / \
  "$work/lss-component.pkg"
mkdir -p "$work/res"
cp "$here/../../LICENSE" "$work/res/LICENSE.txt"
cp "$here/../icons/pkg-background.png" "$work/res/background.png"
sed "s/@VERSION@/$VERSION/g" "$here/distribution.xml" > "$work/distribution.xml"
mkdir -p "$(dirname "$OUT")"
set --
[ -z "${LSS_SIGN_INSTALLER:-}" ] || set -- --sign "$LSS_SIGN_INSTALLER" --timestamp
productbuild --distribution "$work/distribution.xml" --resources "$work/res" \
  --package-path "$work" "$@" "$OUT"
echo "built $OUT"
