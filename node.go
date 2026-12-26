package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed locks/*.json
var lockfiles embed.FS

type dependency struct{ Path, URL, SHA256 string }

// Copy regular JS and data files only. No npm lifecycle hooks, symlinks,
// foreign shared objects, executable file modes or user npm configuration.
func unpackJS(file, dest string, harness string) error {
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer gz.Close()
	seen := map[string]bool{}
	tr := tar.NewReader(io.LimitReader(gz, 900<<20))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		_, rel, ok := strings.Cut(strings.TrimPrefix(h.Name, "./"), "/")
		rel = strings.TrimPrefix(rel, "./")
		if !ok || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || strings.Contains(rel, "\\") {
			return errors.New("无效 npm 文件路径")
		}
		// Some npm archives contain both ./path and path with identical
		// contents. Never overwrite a different file or accept a traversal.
		dst := filepath.Join(dest, rel)
		if seen[rel] {
			check := sha256.New()
			if _, err := io.Copy(check, tr); err != nil {
				return err
			}
			if sum, err := digest(dst); err != nil || sum != fmt.Sprintf("%x", check.Sum(nil)) {
				return fmt.Errorf("conflicting duplicate %q", rel)
			}
			continue
		}
		if harness == "nova" && strings.HasPrefix(rel, "node_modules/") {
			continue
		}
		if harness == "cursor" && (rel == "rg" || filepath.Ext(rel) == ".node") && !strings.Contains(rel, "/prebuilds/") {
			// Cursor's Linux arm64 archive includes unrelated prebuilds too.
			// Only the pinned native modules belonging to this target are used.
			switch rel {
			case "rg", "node_sqlite3.node", "file_service.linux-arm64-gnu.node", "tree_sitter_bash_binding.node",
				"node_modules/tree-sitter/build/Release/tree_sitter_runtime_binding.node",
				"node_modules/tree-sitter-bash/build/Release/tree_sitter_bash_binding.node",
				"auth-linux-napi.linux-arm64-gnu.node", "pty.node", "tree_sitter_runtime_binding.node", "merkle-tree-napi.linux-arm64-gnu.node":
				dst := filepath.Join(dest, rel)
				if e = copyEntry(tr, dst, 96<<20, 0600); e != nil {
					return e
				}
				if e = sign(dst); e != nil {
					return e
				}
			}
			continue
		}
		switch filepath.Ext(rel) {
		case ".exe", ".dll", ".node", ".dylib", ".map", ".ts":
			continue
		}
		var b [4]byte
		n, e := io.ReadFull(tr, b[:])
		if e != nil && e != io.ErrUnexpectedEOF && e != io.EOF {
			return e
		}
		if string(b[:]) == "\x7fELF" || string(b[:]) == "\xcf\xfa\xed\xfe" {
			continue
		}
		seen[rel] = true
		if e = copyEntry(io.MultiReader(strings.NewReader(string(b[:n])), tr), filepath.Join(dest, rel), 240<<20, 0600); e != nil {
			return e
		}
	}
}
func installDeps(root, app, harness string) error {
	raw, e := lockfiles.ReadFile("locks/" + harness + ".json")
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var deps []dependency
	if e = json.Unmarshal(raw, &deps); e != nil {
		return e
	}
	// Bound memory and requests on shared storage. Each destination is
	// inside a new directory. Wait for every writer before returning.
	workers := make(chan struct{}, 6)
	var wg sync.WaitGroup
	var failure error
	var first sync.Once
	for _, d := range deps {
		workers <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-workers; wg.Done() }()
			install := func() error {
				if !filepath.IsLocal(d.Path) || !strings.HasPrefix(d.Path, "node_modules/") || !strings.HasPrefix(d.URL, "https://registry.npmjs.org/") {
					return errors.New("依赖来源或路径无效")
				}
				file, e := cached(root, d.URL, d.SHA256)
				if e != nil {
					return e
				}
				folder := filepath.Join(app, d.Path)
				if e = unpackJS(file, folder, ""); e != nil {
					return e
				}
				// Only these exact member names in the locked
				// dependencies are shipped as native binaries.
				if harness == "omp" && d.Path == "node_modules/@oh-my-pi/pi-natives-linux-arm64" {
					dst := filepath.Join(app, "node_modules/@oh-my-pi/pi-natives/native/pi_natives.linux-arm64.node")
					if e = unpackOne(file, "tar.gz", "package/pi_natives.linux-arm64.node", dst); e != nil {
						return e
					}
					return sign(dst)
				}
				if harness == "deepseek" {
					members := map[string][]string{
						"node_modules/node-addon-require-builtin-linux-arm64-gnu": {"prebuilt/linux-arm64-gnu-napi-v9.node"},
						"node_modules/@deepseek-ai/node-addon-system-linux-arm64": {"bin/glibc/system.node", "bin/landlock-run"},
						"node_modules/@vscode/ripgrep-linux-arm64":                {"bin/rg"},
						"node_modules/@img/sharp-libvips-linux-arm64":             {"lib/libvips-cpp.so.8.18.7"},
						"node_modules/@img/sharp-linux-arm64":                     {"lib/sharp-linux-arm64-0.35.5.node"},
						"node_modules/@koromix/koffi-linux-arm64":                 {"linux_arm64/koffi.node"},
					}[d.Path]
					for _, name := range members {
						dst := filepath.Join(folder, name)
						if e = unpackOne(file, "tar.gz", "package/"+name, dst); e != nil {
							return e
						}
						if e = sign(dst); e != nil {
							return e
						}
					}
				}
				if harness == "dirac" {
					member := map[string]string{
						"node_modules/@vscode/ripgrep-linux-arm64":    "bin/rg",
						"node_modules/@img/sharp-linux-arm64":         "lib/sharp-linux-arm64.node",
						"node_modules/@img/sharp-libvips-linux-arm64": "lib/libvips-cpp.so.8.17.3",
					}[d.Path]
					if member != "" {
						dst := filepath.Join(folder, member)
						if e = unpackOne(file, "tar.gz", "package/"+member, dst); e != nil {
							return e
						}
						return sign(dst)
					}
				}
				return nil
			}
			if err := install(); err != nil {
				first.Do(func() { failure = fmt.Errorf("%s: %w", d.Path, err) })
			}
		}()
	}
	wg.Wait()
	return failure
}
func installJS(root, dir string, p Package, file string) error {
	url, hash := "https://registry.npmjs.org/node-linux-arm64/-/node-linux-arm64-24.12.0.tgz", "239dbdb99692cc6737acb28624608e887a831c23133a2932b907f7f9c2bea5bc"
	member := "package/bin/node"
	if p.Harness == "deepseek" {
		url = "https://registry.npmjs.org/node-linux-arm64/-/node-linux-arm64-24.22.3.tgz"
		hash = "ecdab33ad827e0bf4a856981f274ea7f2acdb942f9c517efb34edd9171c84d0d"
	}
	if p.Runtime == "bun" || p.Runtime == "cortex" {
		url = "https://registry.npmjs.org/@oven/bun-linux-aarch64/-/bun-linux-aarch64-1.5.0.tgz"
		hash = "ede5afe3192cab3d7cfcb808735136e214ee831e062695aeabec5c056aed9a28"
		member = "package/bin/bun"
	}
	node, e := cached(root, url, hash)
	if e != nil {
		return e
	}
	target := filepath.Join(dir, "program")
	if e = unpackOne(node, "tar.gz", member, target); e != nil {
		return e
	}
	if e = sign(target); e != nil {
		return e
	}
	app := filepath.Join(dir, "app")
	if p.Runtime == "cortex" {
		return installCortex(app, file, p.RelativeFilePath)
	}
	if p.Harness == "zcode" {
		e = installZCode(root, app, file)
	} else {
		e = unpackJS(file, app, p.Harness)
	}
	if e != nil {
		return e
	}
	if e = installDeps(root, app, p.Harness); e != nil {
		return e
	}
	if p.Runtime == "bun" || p.Runtime == "cortex" {
		return nil
	}
	if e = os.Mkdir(filepath.Join(dir, "bin"), 0700); e != nil {
		return e
	}
	wrapper := "#!/bin/sh\nset -eu\ndir=" + shellQuote(dir) + "\n" + `exec "$dir/lib/ld-linux-aarch64.so.1" --inhibit-cache --library-path "$dir/lib" "$dir/program" --require "$dir/exec.cjs" "$@"
`
	if e = os.WriteFile(filepath.Join(dir, "bin/node"), []byte(wrapper), 0755); e != nil {
		return e
	}
	// Node under an explicit ELF loader sees ld.so as its executable. Keep
	// self-relaunch and child_process.fork on the private runtime.
	hook := "process.execPath = require('node:path').join(__dirname,'bin','node')\n"
	if p.Harness == "nova" {
		hook += `const os = require('node:os')
const info = os.userInfo
os.userInfo = options => {
  try { return info(options) } catch (e) {
    if (e.code !== 'ENOENT' && e.errno !== -2) throw e
    return { username: 'currentUser', uid: process.getuid(), gid: process.getgid(), homedir: os.homedir(), shell: process.env.SHELL || '/usr/bin/zsh' }
  }
}
require('node:module').syncBuiltinESMExports()
`
	}
	return os.WriteFile(filepath.Join(dir, "exec.cjs"), []byte(hook), 0600)
}
