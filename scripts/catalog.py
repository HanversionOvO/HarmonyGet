"""Generate the single-file source from the reviewable, versioned manifests."""
from pathlib import Path
import json
import sys

root = Path(__file__).resolve().parents[1]
packages = []
for path in sorted((root / "manifests").rglob("*.json")):
    item = json.loads(path.read_text())
    name = item['PackageIdentifier']
    version = item['PackageVersion']
    assert path == root / 'manifests' / name[0].lower() / Path(*name.split('.')) / (version or 'pending') / (name + '.json')
    packages.append(item)
out = json.dumps(dict(SchemaVersion=1, Packages=packages), indent=2, ensure_ascii=False) + '\n'
if '--check' in sys.argv:
    if not packages or (root / 'catalog.json').read_text() != out:
        sys.exit('Stale catalog. Run python3 scripts/catalog.py')
else:
    (root / 'catalog.json').write_text(out)
