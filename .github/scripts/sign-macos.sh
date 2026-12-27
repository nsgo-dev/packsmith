#!/usr/bin/env bash
set -euo pipefail

: "${MACOS_CERTIFICATE:?}" "${MACOS_CERTIFICATE_PASSWORD:?}" "${APPSTORE_API_KEY_P8:?}"
: "${NSGO_NOTARY_KEY_ID:?}" "${NSGO_NOTARY_ISSUER:?}" "${NSGO_UPDATES_KEY:?}" "${VERSION:?}"

credentials=$(mktemp -d "$RUNNER_TEMP/packsmith.XXXXXXXX")
keychain="$credentials/signing.keychain-db"
export NSGO_NOTARY_KEY="$credentials/AuthKey_$NSGO_NOTARY_KEY_ID.p8"
cleanup() {
  security delete-keychain "$keychain" 2>/dev/null || true
  rm -f "$credentials/cert.p12" "$NSGO_NOTARY_KEY"
  rmdir "$credentials"
}
trap cleanup EXIT

password=$(openssl rand -base64 32)
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
printf '%s' "$MACOS_CERTIFICATE" | base64 --decode > "$credentials/cert.p12"
security import "$credentials/cert.p12" -k "$keychain" -P "$MACOS_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
rm "$credentials/cert.p12"
security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" >/dev/null
security list-keychains -d user -s "$keychain" "$HOME/Library/Keychains/login.keychain-db"
identity="Developer ID Application: YLDM Co., Ltd. (LXCL4Z68GU)"
security find-identity -v -p codesigning "$keychain" | grep -F "$identity"
printf '%s' "$APPSTORE_API_KEY_P8" | base64 --decode > "$NSGO_NOTARY_KEY"
unset MACOS_CERTIFICATE MACOS_CERTIFICATE_PASSWORD APPSTORE_API_KEY_P8 password

go tool nsgo build -target macos_universal -sign "$identity" -release-notes notes.md
app="dist/Packsmith-$VERSION-macos_universal/Packsmith.app"
dmg="dist/releases/packsmith-$VERSION-macos-universal.dmg"
archs=$(lipo -archs "$app/Contents/MacOS/Packsmith")
for arch in arm64 x86_64; do
  if [[ " $archs " != *" $arch "* ]]; then
    echo "::error::Missing $arch in Packsmith (found $archs)"
    exit 1
  fi
done
codesign --verify --deep --strict "$app"
codesign --verify --strict "$dmg"
xcrun stapler validate "$app"
xcrun stapler validate "$dmg"
spctl --assess --type execute --verbose "$app"
