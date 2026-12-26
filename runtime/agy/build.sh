#!/bin/sh
set -eu
cd "$(dirname "$0")"
obj=$(mktemp)
trap 'rm -f "$obj"' EXIT
clang --target=aarch64-linux-gnu -c deny-userns.S -o "$obj"
llvm-objcopy -O binary --only-section=.text "$obj" deny-userns.bin
