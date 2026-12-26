#!/bin/bash
# Build natively on a clean Linux ARM64 machine.
set -euo pipefail
test "$(uname -m)" = aarch64
dir=$(cd "$(dirname "$0")" && pwd)
out=$PWD/artifacts
mkdir -p "$out"
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
cd "$build"
curl --retry 3 -fsSL https://ftp.gnu.org/gnu/glibc/glibc-2.44.tar.xz -o glibc-2.44.tar.xz
echo '37f600f2bef3c5e8300147059568b2a2e40a7ad6ccc65ce942556d49429cc667  glibc-2.44.tar.xz' | sha256sum -c -
tar -xf glibc-2.44.tar.xz
python3 "$dir/prepare.py" glibc-2.44
cp "$dir"/{build.sh,prepare.py} glibc-2.44/
tar -cJf "$out/hg-runtime-2.44.2-source.tar.xz" glibc-2.44 &
pack=$!
mkdir build && cd build
export CFLAGS="-O2 -g0 -ffile-prefix-map=$build=/usr/src"
../glibc-2.44/configure --prefix=/usr --libdir=/usr/lib --disable-werror --disable-profile --disable-static-pie --disable-multi-arch
make -j"$(nproc)" >build.log 2>&1 || { grep -C3 -e 'error:' -e '\*\*\*' build.log | tail -80 || true; tail -25 build.log; exit 1; }
make install DESTDIR="$build/stage" >install.log 2>&1 || { tail -20 install.log; exit 1; }
mkdir -p "$build/runtime"
for name in ld-linux-aarch64.so.1 libc.so.6 libm.so.6 libdl.so.2 libpthread.so.0 librt.so.1 libresolv.so.2; do
    file=$(find "$build/stage" -name "$name" -type f -print -quit)
    test -n "$file"
    cp "$file" "$build/runtime/$name"
    strip --strip-unneeded "$build/runtime/$name"
done
cp ../glibc-2.44/{COPYINGv2,COPYINGv3,COPYING.LESSERv2,COPYING.LIB,LICENSES} "$build/runtime/"
cd "$build"
runtime/ld-linux-aarch64.so.1 --library-path "$build/runtime" /usr/bin/true
wait "$pack"
tar --sort=name --mtime=@0 --owner=0 --group=0 -czf "$out/hg-runtime-2.44.2-arm64.tar.gz" runtime
sha256sum "$out"/*
