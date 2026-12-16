#!/bin/sh
# Signing and notarizing on a macOS runner, used by the release and CI workflows.
#
#   signing.sh setup                 import the Developer ID certificates into a
#                                    temporary keychain; writes LSS_SIGN_APP and
#                                    LSS_SIGN_INSTALLER to $GITHUB_ENV
#   signing.sh sign <binary...>      sign programs (hardened runtime, timestamp)
#   signing.sh notarize <file>       send a .pkg or .zip to Apple and wait;
#                                    a .pkg gets the ticket stapled to it.
#                                    Exits 75 when Apple's service is failing
#                                    (the file stays signed, not notarized)
#
# Needs MACOS_CERTS_P12 (base64 of a .p12 with both certificates),
# MACOS_CERTS_PASSWORD, APPLE_ID, APPLE_APP_PASSWORD and APPLE_TEAM_ID.
set -eu

case "$1" in
setup)
  kc="$RUNNER_TEMP/lss-signing.keychain-db"
  kp="$(uuidgen)"
  security create-keychain -p "$kp" "$kc"
  security set-keychain-settings -lut 21600 "$kc"
  security unlock-keychain -p "$kp" "$kc"
  if ! printf '%s' "$MACOS_CERTS_P12" | tr -d ' \r\n' | base64 --decode > "$RUNNER_TEMP/certs.p12" 2>/dev/null; then
    echo "MACOS_CERTS_P12 is not base64 text: copy it again with  base64 -i lss-certs.p12 | pbcopy"
    exit 1
  fi
  # say what arrived without showing it: a .p12 is DER, starting with 0x30
  size="$(wc -c < "$RUNNER_TEMP/certs.p12" | tr -d ' ')"
  head="$(head -c 1 "$RUNNER_TEMP/certs.p12" | od -An -tx1 | tr -d ' ')"
  echo "MACOS_CERTS_P12 decodes to $size bytes (first byte 0x$head; a .p12 starts with 0x30)"
  echo "MACOS_CERTS_PASSWORD is ${#MACOS_CERTS_PASSWORD} characters long"
  if [ "$head" != 30 ]; then
    echo "that is not a .p12 file: export it again and copy it with  base64 -i lss-certs.p12 | pbcopy"
    exit 1
  fi
  if ! security import "$RUNNER_TEMP/certs.p12" -k "$kc" -P "$MACOS_CERTS_PASSWORD" \
    -T /usr/bin/codesign -T /usr/bin/productsign -T /usr/bin/productbuild; then
    echo "the .p12 did not open with MACOS_CERTS_PASSWORD: check that it is the password set when exporting,"
    echo "or export again and update both MACOS_CERTS_P12 and MACOS_CERTS_PASSWORD"
    exit 1
  fi
  rm -f "$RUNNER_TEMP/certs.p12"
  security set-key-partition-list -S apple-tool:,apple: -s -k "$kp" "$kc" >/dev/null
  # search this keychain first (productbuild has no --keychain option)
  security list-keychains -d user -s "$kc" $(security list-keychains -d user | tr -d '"')
  app="$(security find-identity -v -p codesigning "$kc" | awk '/Developer ID Application/ {print $2; exit}')"
  inst="$(security find-identity -v -p basic "$kc" | awk '/Developer ID Installer/ {print $2; exit}')"
  if [ -z "$app" ] || [ -z "$inst" ]; then
    echo "MACOS_CERTS_P12 must hold both a Developer ID Application and a Developer ID Installer certificate with their private keys:"
    security find-identity -v -p basic "$kc"
    exit 1
  fi
  echo "LSS_SIGN_APP=$app" >> "$GITHUB_ENV"
  echo "LSS_SIGN_INSTALLER=$inst" >> "$GITHUB_ENV"
  echo "signing identities ready"
  ;;
sign)
  shift
  for f in "$@"; do
    codesign --force --options runtime --timestamp --sign "$LSS_SIGN_APP" "$f"
    codesign --verify --strict --verbose=2 "$f"
  done
  ;;
notarize)
  # pasted secrets often carry a stray space or line break
  APPLE_TEAM_ID="$(printf '%s' "$APPLE_TEAM_ID" | tr -d ' \t\r\n')"
  APPLE_ID="$(printf '%s' "$APPLE_ID" | tr -d ' \t\r\n')"
  case "$APPLE_TEAM_ID" in
  [A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9][A-Z0-9]) ;;
  *)
    other="$(printf '%s' "$APPLE_TEAM_ID" | tr -d 'A-Z0-9' | wc -c | tr -d ' ')"
    lower="$(printf '%s' "$APPLE_TEAM_ID" | tr -cd 'a-z' | wc -c | tr -d ' ')"
    echo "APPLE_TEAM_ID must be the 10-character Team ID (capital letters and digits) from Membership details at developer.apple.com."
    echo "It has ${#APPLE_TEAM_ID} characters, $lower of them lowercase letters and $other other than capitals and digits."
    exit 1 ;;
  esac
  case "$APPLE_ID" in *@*) ;; *) echo "APPLE_ID must be the email address you sign in to developer.apple.com with"; exit 1 ;; esac
  # check the Apple ID, app-specific password and team first: a wrong one
  # is the person's to fix, a failing service is not
  if hist="$(xcrun notarytool history --apple-id "$APPLE_ID" --password "$APPLE_APP_PASSWORD" \
    --team-id "$APPLE_TEAM_ID" --output-format json 2>&1)"; then
    echo "Apple ID, app-specific password and team accepted by the notary service"
  else
    echo "$hist"
    case "$hist" in
    *"status code: 5"*|*"try again"*) echo "the notary service is failing; not notarized this time"; exit 75 ;;
    esac
    echo "the notary service refused APPLE_ID / APPLE_APP_PASSWORD / APPLE_TEAM_ID"
    exit 1
  fi
  # Apple's service sometimes answers 5xx ("Please try again at a later
  # time"): try again a few times before giving up
  for try in 1 2 3 4; do
    out="$(xcrun notarytool submit "$2" --apple-id "$APPLE_ID" --password "$APPLE_APP_PASSWORD" \
      --team-id "$APPLE_TEAM_ID" --wait --output-format json 2>&1)" || true
    echo "$out"
    case "$out" in *"status code: 5"*|*"try again"*) echo "Apple's notary service failed (try $try of 4); waiting"; sleep $((try * 30)) ;; *) break ;; esac
  done
  # the JSON answer, without any progress lines around it
  field() { printf '%s' "$out" | python3 -c 'import json,sys; t=sys.stdin.read(); print(json.loads(t[t.find("{"):t.rfind("}")+1]).get(sys.argv[1],""))' "$1" 2>/dev/null || true; }
  id="$(field id)"
  status="$(field status)"
  case "$out" in *"status code: 5"*|*"try again"*)
    [ -n "$status" ] || { echo "the notary service kept failing; $2 is signed but not notarized"; exit 75; } ;;
  esac
  if [ "$status" != Accepted ]; then
    echo "notarization of $2 was not accepted (status: ${status:-none})"
    [ -n "$id" ] && xcrun notarytool log "$id" --apple-id "$APPLE_ID" --password "$APPLE_APP_PASSWORD" --team-id "$APPLE_TEAM_ID" || true
    exit 1
  fi
  case "$2" in *.pkg) xcrun stapler staple "$2" && xcrun stapler validate "$2" ;; esac
  ;;
*)
  echo "usage: signing.sh setup | sign <binary...> | notarize <file>"; exit 2 ;;
esac
