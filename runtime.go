package main

import (
	"os"
	"path/filepath"
)

const bashURL = "https://github.com/HanversionOvO/HarmonyGet/releases/download/shell-v5.3.20/hg-bash-5.3.20-arm64.tar.gz"
const bashHash = "caae00fc907b3d309a8e19f4d4180bbfe9f608ed4f6492c40b2274ebe0aaa782"

func (p Package) needsBash() bool {
	return (p.Runtime == "hg-glibc" && p.PackageRevision >= 3) || (p.Command == "codex" && p.PackageRevision >= 5)
}

func addBash(root, dir string, p Package) error {
	url, checksum := bashURL, bashHash
	if p.Command == "codex" {
		url = "https://github.com/HanversionOvO/HarmonyGet/releases/download/shell-v5.3.20-r2/hg-bash-5.3.20-r2-arm64.tar.gz"
		checksum = "908497d5270789d9c517a41179035c0031c5d4eea8b25642838d1c42c2833026"
	}
	archive, err := cached(root, url, checksum)
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "shell")
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err = extract(archive, dir, map[string]string{"bash": "bash", "COPYING": "BASH-COPYING", "MUSL-COPYRIGHT": "MUSL-COPYRIGHT"}); err != nil {
		return err
	}
	return sign(filepath.Join(dir, "bash"))
}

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
	if p.needsBash() {
		head += `export SHELL="$dir/shell/bash"
export PATH="$dir/shell:${PATH:-/usr/bin:/bin}"
`
		if p.Command == "claude" {
			head += `export CLAUDE_CODE_SHELL="$SHELL"
`
		}
	}
	switch p.Command {
	case "codex":
		// Codex uses Rustls and the Linux root-store discovery paths miss
		// HarmonyOS's cacert.pem. Keep all user trust overrides intact.
		return head + `if [ -z "${CODEX_CA_CERTIFICATE:-}" ] && [ -z "${SSL_CERT_FILE:-}" ] && [ -z "${SSL_CERT_DIR:-}" ]; then
    for cert in /etc/ssl/certs/cacert.pem /system/etc/ssl/certs/cacert.pem; do
        if [ -f "$cert" ] && [ -r "$cert" ] && [ -s "$cert" ]; then
            export CODEX_CA_CERTIFICATE="$cert"
            break
        fi
    done
fi
exec "$dir/codex" --disable daemon_auto_start --disable daemon_updates "$@"
`
	case "agy":
		head += "export AGY_CLI_DISABLE_AUTO_UPDATE=1\n"
	case "claude":
		head += "export DISABLE_AUTOUPDATER=1\n"
	}
	return head + `exec "$dir/lib/ld-linux-aarch64.so.1" --inhibit-cache --library-path "$dir/lib" "$dir/` + p.Command + `" "$@"
`
}
