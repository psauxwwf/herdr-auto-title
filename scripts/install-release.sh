#!/bin/sh
set -eu

# Keep the release tag and checksum in sync with the published GitHub asset.
version=v0.0.2
checksum=5fc5090066b25c24ab02e17cf3d643485ba858e731b9d88ec8865f61c4ce0082
asset=herdr-auto-title_linux_amd64.tar.gz
url="https://github.com/psauxwwf/herdr-auto-title/releases/download/$version/$asset"

if [ "$(uname -s)" != Linux ]; then
	echo "herdr-auto-title: release installation supports Linux only" >&2
	exit 1
fi
case "$(uname -m)" in
x86_64 | amd64) ;;
*)
	echo "herdr-auto-title: no release binary for this architecture (requires amd64)" >&2
	exit 1
	;;
esac

tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/herdr-auto-title.XXXXXXXX")
trap 'rm -rf "$tmpdir"' EXIT
trap 'exit 1' HUP INT TERM
archive=$tmpdir/$asset
binary=$tmpdir/herdr-auto-title

curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --tlsv1.2 \
	--output "$archive" "$url"
printf '%s  %s\n' "$checksum" "$archive" | sha256sum --check --status || {
	echo "herdr-auto-title: release checksum mismatch" >&2
	exit 1
}
tar -xOf "$archive" herdr-auto-title >"$binary"
chmod 755 "$binary"
mkdir -p bin
mv "$binary" bin/herdr-auto-title
echo "Installed herdr-auto-title $version (linux/amd64)"
