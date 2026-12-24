#!/bin/bash
# Creates the self-signed code signing identity of this Mac's builds, so that
# make-app.sh signs every build the same way and macOS keeps the Screen
# Recording and Accessibility grants across rebuilds. (An ad hoc signature
# changes with every build, and macOS then treats the app as a new one: the
# switches in System Settings stay on, but for the old build.)
#
# The identity lives in a keychain of its own, not the login keychain:
#   ~/Library/Keychains/desklink-signing.keychain-db
# unlocked with a random password kept next to it (only you can read it), so
# make-app.sh can sign from a script or over SSH without a prompt.
#
# Note: any program running as you could sign itself with this identity and
# so get the permissions you granted to DeskLink. Releases use it too, as
# there is no Developer ID: keep the keychain and its password file, since
# with another identity macOS asks for every permission again.
#
#   apps/remote-control/macos/dev-cert.sh            create (once per Mac)
#   apps/remote-control/macos/dev-cert.sh --remove   delete it again
set -euo pipefail

name="DeskLink Signing"
kc="$HOME/Library/Keychains/desklink-signing.keychain-db"
pwfile="$HOME/Library/Keychains/desklink-signing.password"

if [ "${1:-}" = "--remove" ]; then
    security delete-keychain "$kc" 2>/dev/null || rm -f "$kc"
    rm -f "$pwfile"
    echo "removed $kc"
    exit 0
fi

if [ -f "$kc" ] && [ -f "$pwfile" ]; then
    echo "already there: \"$name\" in $kc"
    exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
umask 077
pw=$(/usr/bin/openssl rand -hex 24)

cat > "$tmp/req.cnf" <<EOF
[req]
distinguished_name = dn
x509_extensions = ext
prompt = no
[dn]
CN = $name
[ext]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
EOF
/usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -days 7300 -config "$tmp/req.cnf" \
    -keyout "$tmp/key.pem" -out "$tmp/cert.pem" 2>/dev/null
/usr/bin/openssl pkcs12 -export -inkey "$tmp/key.pem" -in "$tmp/cert.pem" -name "$name" \
    -out "$tmp/id.p12" -passout "pass:$pw"

rm -f "$kc"
security create-keychain -p "$pw" "$kc"
security set-keychain-settings "$kc"          # no auto-lock
security unlock-keychain -p "$pw" "$kc"
security import "$tmp/id.p12" -k "$kc" -P "$pw" -x -T /usr/bin/codesign >/dev/null
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$pw" "$kc" >/dev/null
printf '%s' "$pw" > "$pwfile"
chmod 600 "$pwfile"
echo "created \"$name\" in $kc"
