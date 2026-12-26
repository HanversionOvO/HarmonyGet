#!/bin/bash
# Compile a private non-interactive command runner, including the C library.
set -euo pipefail
test "$(uname -m)" = aarch64
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
out=$PWD/artifacts
mkdir -p "$out"
cd "$work"
curl --retry 3 --retry-all-errors -fsSL https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz -o bash-5.3.tar.gz
for n in {001..020}; do
  curl --retry 3 --retry-all-errors -fsSL "https://ftp.gnu.org/gnu/bash/bash-5.3-patches/bash53-$n" -o "bash53-$n"
done
wait
sha256sum -c "$here/bash-sums.txt"
tar -xzf bash-5.3.tar.gz
cd bash-5.3
for patchfile in ../bash53-*; do patch -p0 < "$patchfile"; done
# In a HarmonyOS utility process /etc/profile may be a system link whose
# target is not readable. Continue with the user's normal login files.
python3 - <<'PATCH'
from pathlib import Path
shell = Path('shell.c')
source = shell.read_text()
anchor = '  maybe_execute_file (SYS_PROFILE, 1);'
if source.count(anchor) != 1:
    raise SystemExit('Unexpected Bash profile loader')
shell.write_text(source.replace(anchor, '  if (access (SYS_PROFILE, R_OK) == 0)\n  ' + anchor))
PATCH
cp "$here"/{bash.sh,bash-sums.txt} .
tar -czf "$out/hg-bash-5.3.20-r2-source.tar.gz" -C "$work" bash-5.3
CC=musl-gcc CFLAGS="-O2 -ffile-prefix-map=$work=/usr/src" LDFLAGS="-static" ./configure \
  --enable-static-link --disable-readline --disable-nls --without-bash-malloc \
  --disable-rpath --disable-progcomp --prefix=/usr
make -j"$(nproc)" >build.log 2>&1 || { tail -50 build.log; exit 1; }
strip bash
./bash --norc --noprofile -c 'echo "$BASH_VERSION"'
if readelf -l bash | grep INTERP; then exit 1; fi
cp /usr/share/doc/musl/copyright MUSL-COPYRIGHT
tar --mtime=@0 --owner=0 --group=0 -czf "$out/hg-bash-5.3.20-r2-arm64.tar.gz" bash COPYING MUSL-COPYRIGHT
sha256sum "$out"/*
