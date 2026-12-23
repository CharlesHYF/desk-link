#!/bin/bash
# Wraps a macOS desklink binary into "DeskLink.app" (Info.plist,
# icon, code signature). macOS grants Screen Recording and Accessibility to
# the app, so hosting needs the bundle; viewing works from the bare binary too.
#
#   apps/remote-control/macos/make-app.sh [binary] [output dir] [tailnet-helper]
#
# binary:     default target/debug/desklink (build it first)
# output dir: default target/macos
# tailnet-helper: the built-in Tailscale node (apps/tailnet-helper/build.sh);
#             default: next to the binary, and left out when it is not there
# RC_BUILD_VERSION   the version to write (default: the workspace version)
# RC_SIGN_MODE       debug (default for local builds and existing CI artifacts)
#                    or release (requires a Developer ID Application identity).
#                    This is independent of Cargo's optimization profile.
# RC_SIGN_IDENTITY   codesign identity. In debug mode, prefer the fixed
#                    dev-cert.sh identity to keep TCC grants, else ad hoc.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
bin=${1:-$root/target/debug/desklink}
out=${2:-$root/target/macos}
helper=${3:-$(dirname "$bin")/tailnet-helper}
version=${RC_BUILD_VERSION:-$(sed -n 's/^version = "\(.*\)"/\1/p' "$root/Cargo.toml" | head -1)}
mode=${RC_SIGN_MODE-debug}
identity=${RC_SIGN_IDENTITY:-}
sign_args=()
sign_keychain=
case "$mode" in
    debug)
        dev_kc="$HOME/Library/Keychains/desklink-signing.keychain-db"
        dev_pw="$HOME/Library/Keychains/desklink-signing.password"
        if [ -z "$identity" ] && [ -f "$dev_kc" ] && [ -f "$dev_pw" ]; then
            security unlock-keychain -p "$(cat "$dev_pw")" "$dev_kc"
            identity="DeskLink Signing"
            sign_args=(--keychain "$dev_kc")
            sign_keychain=$dev_kc
        fi
        identity=${identity:--}
        if [ "$identity" = - ]; then
            echo "warning: debug ad-hoc signature, not for distribution (use RC_SIGN_MODE=release with RC_SIGN_IDENTITY)" >&2
        fi
        ;;
    release)
        if [[ "$identity" != "Developer ID Application:"*[![:space:]]* ]]; then
            echo "release signing requires RC_SIGN_IDENTITY to start with 'Developer ID Application:' followed by a name" >&2
            exit 1
        fi
        ;;
    *) echo "RC_SIGN_MODE must be debug or release" >&2; exit 1 ;;
esac

if [ $# -ge 3 ] && [ ! -x "$helper" ]; then
    echo "no tailnet-helper at $helper (apps/tailnet-helper/build.sh first)" >&2
    exit 1
fi
[ -x "$bin" ] || { echo "no binary at $bin (cargo build -p remote-control first)" >&2; exit 1; }

# Build on the destination filesystem. Nothing touches the old app until
# the new bundle has passed verification.
mkdir -p "$out"
dest="$out/DeskLink.app"
if [[ -L "$dest" || ( -e "$dest" && ! -d "$dest" ) ]]; then
    echo "refusing to replace non-directory or symbolic link: $dest" >&2
    exit 1
fi
tmp=$(mktemp -d "$out/.rc-app.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
app="$tmp/DeskLink.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$bin" "$app/Contents/MacOS/desklink"
cp "$(dirname "$bin")/desklink-cleanup" "$app/Contents/MacOS/desklink-cleanup"
if [ -x "$helper" ]; then
    cp "$helper" "$app/Contents/MacOS/tailnet-helper"
else
    echo "warning: no tailnet-helper, this build has no built-in Tailscale" >&2
fi
sed "s/@VERSION@/$version/g" "$here/Info.plist" > "$app/Contents/Info.plist"
printf 'APPL????' > "$app/Contents/PkgInfo"

# The icon: the Windows .ico's largest picture, at every size an .icns has.
sips -s format png "$root/apps/remote-control/assets/icon.ico" --out "$tmp/icon.png" >/dev/null
mkdir "$tmp/AppIcon.iconset"
for s in 16 32 128 256 512; do
    sips -z $s $s "$tmp/icon.png" --out "$tmp/AppIcon.iconset/icon_${s}x${s}.png" >/dev/null
    d=$((s * 2))
    sips -z $d $d "$tmp/icon.png" --out "$tmp/AppIcon.iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$tmp/AppIcon.iconset" -o "$app/Contents/Resources/AppIcon.icns"

# codesign only finds an identity in the keychain search list. That list is
# per home directory, so a throwaway home leaves the user's own list alone.
sign_home=$HOME
if [ -n "$sign_keychain" ]; then
    sign_home="$tmp/home"
    mkdir -p "$sign_home/Library/Preferences"
    HOME="$sign_home" security list-keychains -d user -s "$sign_keychain"
fi
for program in tailnet-helper desklink-cleanup; do
    if [ -x "$app/Contents/MacOS/$program" ]; then
        HOME="$sign_home" codesign --force --sign "$identity" ${sign_args[@]+"${sign_args[@]}"} --identifier "com.charleshyf.desklink.$program" "$app/Contents/MacOS/$program"
    fi
done
HOME="$sign_home" codesign --force --sign "$identity" ${sign_args[@]+"${sign_args[@]}"} --identifier com.charleshyf.desklink "$app"
if [ "$mode" = release ]; then
    # Check the resolved leaf too; the supplied identity is only a search string.
    codesign --verify --strict -R='anchor apple generic and certificate leaf[subject.CN] = "Developer ID Application:"*' "$app"
else
    codesign --verify --strict "$app"
fi

# A pair of mv operations leaves a gap. Darwin's RENAME_SWAP atomically
# places the old bundle inside tmp for the EXIT trap. Fail closed if the
# volume cannot exchange directories. RENAME_EXCL protects first install.
/usr/bin/swift - "$app" "$dest" <<'SWIFT'
import Darwin
let src = CommandLine.arguments[1], dst = CommandLine.arguments[2]
let flags = access(dst, F_OK) == 0 ? RENAME_SWAP : RENAME_EXCL
if renamex_np(src, dst, UInt32(flags)) != 0 {
    perror("cannot install DeskLink.app")
    exit(1)
}
SWIFT
echo "$dest ($version, mode: $mode, signed: $identity)"
