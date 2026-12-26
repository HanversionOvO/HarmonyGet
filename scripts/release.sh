#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
python3 scripts/catalog.py --check
go test ./...
go vet ./...
bash scripts/build.sh
version=$(dist/bin/harmonyget --version)
grep -qx "version=$version" scripts/install.sh
out="$PWD/artifacts/client"
mkdir -p "$out"
asset=HarmonyGet-$version-harmonyos-arm64.tar.gz
python3 - "$out/$asset" <<'PY'
from pathlib import Path
import sys,tarfile,gzip
with open(sys.argv[1], "wb") as fp, gzip.GzipFile(filename='', mode='wb', fileobj=fp, mtime=0) as gz, tarfile.open(fileobj=gz, mode="w") as t:
    for name in ["bin/harmonyget", "libexec/hg-sign", "licenses/Go.txt", "licenses/ohos-selfsign.txt", "licenses/brotli.txt", "licenses/xz.txt"]:
        p=Path("dist") / name
        entry=tarfile.TarInfo(name)
        entry.mode=0o644 if name.endswith(".txt") else 0o755
        entry.size=p.stat().st_size
        with p.open("rb") as f: t.addfile(entry,f)
PY
hash=$(sha256sum "$out/$asset")
sed "s/ARCHIVE_DIGEST/${hash%% *}/" scripts/install.sh > "$out/install.sh"
cp catalog.json "$out/"
(cd "$out"; sha256sum "$asset" install.sh catalog.json > SHA256SUMS)
