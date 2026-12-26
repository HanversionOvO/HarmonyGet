package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Only the cross-platform JS client and public provider configuration
// are selected. The desktop runtime and its macOS libraries never run.
func installZCode(root, app, file string) error {
	for _, pair := range [][2]string{
		{"glm/zcode.cjs", "zcode.cjs"},
		{"config/provider/zcode-builtin.json", "provider/zcode-builtin.json"},
	} {
		if e := unpackOne(file, "zip", "ZCode.app/Contents/Resources/"+pair[0], filepath.Join(app, pair[1])); e != nil {
			return e
		}
	}
	keyring, e := cached(root, "https://registry.npmjs.org/@napi-rs/keyring/-/keyring-2.1.2.tgz", "231aa58ea2aebc0b50bb1502a87a01d99d610dbea5c0e20889b405aa4b213bab")
	if e != nil {
		return e
	}
	dir := filepath.Join(app, "node_modules/@napi-rs")
	if e = unpackJS(keyring, filepath.Join(dir, "keyring"), ""); e != nil {
		return e
	}
	native, e := cached(root, "https://registry.npmjs.org/@napi-rs/keyring-linux-arm64-gnu/-/keyring-linux-arm64-gnu-2.1.2.tgz", "d15365537f71e4e75b06f65d4d839cbc11d86dbdd547faa7d146124fff47080d")
	if e != nil {
		return e
	}
	platform := filepath.Join(dir, "keyring-linux-arm64-gnu")
	if e = unpackJS(native, platform, ""); e != nil {
		return e
	}
	binding := filepath.Join(platform, "keyring.linux-arm64-gnu.node")
	if e = unpackOne(native, "tar.gz", "package/keyring.linux-arm64-gnu.node", binding); e != nil {
		return e
	}
	return sign(binding)
}

// Older Bun standalone binaries read the module table from the last
// bytes of the file. A HarmonyOS ELF also carries signing metadata, so
// unpack the original graph and run the entry in a private Bun instead.
// Graph format: oven-sh/bun bun-v1.3.11 src/StandaloneModuleGraph.zig.
func installCortex(app, archive, member string) error {
	if err := os.MkdirAll(app, 0700); err != nil {
		return err
	}
	tmp := filepath.Join(app, ".upstream")
	if e := unpackOne(archive, "tar.gz", member, tmp); e != nil {
		return e
	}
	defer os.Remove(tmp)
	a, e := os.ReadFile(tmp)
	if e != nil {
		return e
	}
	bad := errors.New("Cortex Code 模块表格式错误")
	if len(a) < 56 || string(a[len(a)-24:len(a)-8]) != "\n---- Bun! ----\n" {
		return bad
	}
	end := len(a) - 56
	read := binary.LittleEndian.Uint32
	length := binary.LittleEndian.Uint64(a[end:])
	if length > uint64(end) {
		return bad
	}
	body := a[end-int(length) : end]
	start, size := int(read(a[end+8:])), int(read(a[end+12:]))
	if start+size > len(body) || size%52 != 0 || read(a[end+16:]) != 0 {
		return bad
	}
	for i := start; i < start+size; i += 52 {
		first, n := int(read(body[i:])), int(read(body[i+4:]))
		offset, m := int(read(body[i+8:])), int(read(body[i+12:]))
		if first+n > start || offset+m > start {
			return bad
		}
		name := strings.TrimPrefix(string(body[first:first+n]), "/$bunfs/root/")
		if filepath.Base(name) != name || !filepath.IsLocal(name) {
			return bad
		}
		data := body[offset : offset+m]
		if i == start {
			if name != "cortex" || !bytes.HasPrefix(data, []byte("#!/usr/bin/env node")) {
				return bad
			}
			data = bytes.ReplaceAll(data, []byte("/$bunfs/root/koffi-"), []byte("./koffi-"))
			if e = os.WriteFile(filepath.Join(app, "cortex.js"), data, 0600); e != nil {
				return e
			}
		} else if strings.HasPrefix(name, "koffi-") && strings.HasSuffix(name, ".node") && len(data) >= 20 && string(data[:4]) == "\x7fELF" && binary.LittleEndian.Uint16(data[18:]) == 183 {
			if e = writeBundleMember(app, name, bytes.NewReader(data), int64(len(data))); e != nil {
				return e
			}
		}
	}
	return nil
}
