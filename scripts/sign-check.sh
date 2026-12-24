#!/bin/sh
# Check that this Mac can sign and notarize a release. Signs and submits nothing, and never
# prints a value from the settings file. README "Release" has the one-time setup.
# scripts/release.sh sources this file, so a failed check stops the release and a passed one
# leaves the four variables exported for the build.
set -eu

settings="$HOME/.config/usage-window-starter/release.env"
settings_name="~/.config/usage-window-starter/release.env"

missing() {
  echo "sign-check: $1" >&2
  exit 1
}

# True when the file belongs to this user and nobody else has any access to it.
owner_only() {
  case "$(/usr/bin/stat -L -f '%u %Lp' "$1")" in
    "$(id -u) "*00) return 0 ;;
  esac
  return 1
}

# Read one KEY=value line. The file is not sourced: a missing quote would make the shell
# print the value in its error message.
setting() {
  sed -n "s/^[[:space:]]*\(export[[:space:]][[:space:]]*\)\{0,1\}$1=//p" "$settings" | tail -1 |
    sed -e 's/[[:space:]]*$//' -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/"
}

[ -f "$settings" ] || missing "no settings file at $settings_name"
owner_only "$settings" || missing "others can read $settings_name: run chmod 600 on it"

ELECTROBUN_DEVELOPER_ID=$(setting ELECTROBUN_DEVELOPER_ID)
ELECTROBUN_APPLEAPIKEYPATH=$(setting ELECTROBUN_APPLEAPIKEYPATH)
ELECTROBUN_APPLEAPIKEY=$(setting ELECTROBUN_APPLEAPIKEY)
ELECTROBUN_APPLEAPIISSUER=$(setting ELECTROBUN_APPLEAPIISSUER)
[ -n "$ELECTROBUN_DEVELOPER_ID" ] || missing "ELECTROBUN_DEVELOPER_ID is not set in $settings_name"
[ -n "$ELECTROBUN_APPLEAPIKEYPATH" ] || missing "ELECTROBUN_APPLEAPIKEYPATH is not set in $settings_name"
[ -n "$ELECTROBUN_APPLEAPIKEY" ] || missing "ELECTROBUN_APPLEAPIKEY is not set in $settings_name"
[ -n "$ELECTROBUN_APPLEAPIISSUER" ] || missing "ELECTROBUN_APPLEAPIISSUER is not set in $settings_name"
case "$ELECTROBUN_APPLEAPIKEYPATH" in
  "~/"* | '$HOME/'*) ELECTROBUN_APPLEAPIKEYPATH="$HOME/${ELECTROBUN_APPLEAPIKEYPATH#*/}" ;;
esac
export ELECTROBUN_DEVELOPER_ID ELECTROBUN_APPLEAPIKEYPATH ELECTROBUN_APPLEAPIKEY ELECTROBUN_APPLEAPIISSUER
echo "Settings: all four values are set"

[ -f "$ELECTROBUN_APPLEAPIKEYPATH" ] || missing "the key file ELECTROBUN_APPLEAPIKEYPATH names does not exist"
owner_only "$ELECTROBUN_APPLEAPIKEYPATH" || missing "others can read the key file ELECTROBUN_APPLEAPIKEYPATH names: run chmod 600 on it"
echo "Key file: found, readable only by you"

case "$ELECTROBUN_DEVELOPER_ID" in
  "Developer ID Application: "*) ;;
  *) missing "ELECTROBUN_DEVELOPER_ID must be the full name, starting with \"Developer ID Application: \"" ;;
esac
security find-identity -v -p codesigning | grep -qF "\"$ELECTROBUN_DEVELOPER_ID\"" ||
  missing "the ELECTROBUN_DEVELOPER_ID identity is not a valid one in: security find-identity -v -p codesigning"
echo "Signing identity: valid, in the keychain"

# notarytool's own message can repeat the values, so say only that it failed.
xcrun notarytool history --key "$ELECTROBUN_APPLEAPIKEYPATH" --key-id "$ELECTROBUN_APPLEAPIKEY" \
  --issuer "$ELECTROBUN_APPLEAPIISSUER" >/dev/null 2>&1 ||
  missing "Apple did not answer notarytool with this key: check the network, the key id, the issuer, and that the key is not revoked"
echo "Notarization: Apple accepts the key"
