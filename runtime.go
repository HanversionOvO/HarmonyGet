package main

import (
	"os"
	"path/filepath"
)

const runtimeURL = "https://github.com/HanversionOvO/HarmonyGet/releases/download/runtime-v2.44.1/hg-runtime-2.44.1-arm64.tar.gz"
const runtimeHash = "646289dd1bcafc99a2f700c0c4545c54f07fdb76c2f873efedc753bbd8b7d9be"

var runtimeLibs = []string{"ld-linux-aarch64.so.1", "libc.so.6", "libdl.so.2", "libm.so.6", "libpthread.so.0", "libresolv.so.2", "librt.so.1"}

func addRuntime(root, dir string) error {
	archive, err := cached(root, runtimeURL, runtimeHash)
	if err != nil {
		return err
	}
	lib := filepath.Join(dir, "lib")
	if err = os.Mkdir(lib, 0700); err != nil {
		return err
	}
	wanted := map[string]string{}
	for _, s := range runtimeLibs {
		wanted["runtime/"+s] = s
	}
	if err = extract(archive, lib, wanted); err != nil {
		return err
	}
	for _, s := range runtimeLibs {
		if err = sign(filepath.Join(lib, s)); err != nil {
			return err
		}
	}
	return nil
}

// These launchers only set process-local options. In particular there is
// no host-wide LD_LIBRARY_PATH, shell init edit or automatic tool approval.
func launcher(p Package, dir string) string {
	// NodeService can launch /bin/sh but lacks the desktop /usr/bin tools.
	// A version directory has its final absolute name before activation.
	head := `#!/bin/sh
set -eu
dir=` + shellQuote(dir) + `
# Shared storage can report a different owner for newly created files.
# Respect app-private temp directories and use the OS temp area in a shell.
case "${TMPDIR:-}" in
    ""|/storage/*)
        if [ -w /tmp ]; then export TMPDIR=/tmp; fi ;;
esac
`
	switch p.Command {
	case "codex":
		return head + `exec "$dir/codex" --disable daemon_auto_start --disable daemon_updates "$@"
`
	case "agy":
		head += "export AGY_CLI_DISABLE_AUTO_UPDATE=1\n"
	case "claude":
		head += "export DISABLE_AUTOUPDATER=1\n"
	}
	return head + `exec "$dir/lib/ld-linux-aarch64.so.1" --inhibit-cache --library-path "$dir/lib" "$dir/` + p.Command + `" "$@"
`
}
