package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Kimchi's bundled napi-rs loader assigns the explicit library and then
// overwrites that assignment with the return value of requireNative().
// Return the actual binding. Never substitute a dummy credential store.
func prepareKimchi(root, dir, file, program string) error {
	const original = "e10935e9ce1c6828de2adc32b230cfaa6e6b16c842edca1bb20b53b0fd1e9fb1"
	const adapted = "1ca62380f1bbd2838ab1b30f52e8302d596f92b7a2444faed528f59e3e3d9c4e"
	if sum, e := digest(program); e != nil || sum != original {
		return errors.New("Kimchi 上游版本不匹配")
	}
	raw, e := os.ReadFile(program)
	if e != nil {
		return e
	}
	before := []byte("nativeBinding = __require(process.env.NAPI_RS_NATIVE_LIBRARY_PATH)")
	after := []byte("return __require(process.env.NAPI_RS_NATIVE_LIBRARY_PATH)")
	if bytes.Count(raw, before) != 1 {
		return errors.New("Kimchi 原生模块入口变更")
	}
	copy(raw[bytes.Index(raw, before):], append(after, bytes.Repeat([]byte{' '}, len(before)-len(after))...))
	if e = os.WriteFile(program, raw, 0600); e != nil {
		return e
	}
	if sum, e := digest(program); e != nil || sum != adapted {
		return errors.New("Kimchi 适配版本校验失败")
	}
	keyring, e := cached(root, "https://registry.npmjs.org/@napi-rs/keyring-linux-arm64-gnu/-/keyring-linux-arm64-gnu-1.3.0.tgz", "8765084a2d3b53d6bb1b731e050d812b94b4bab71aeafe6cff4e46e773e0e0e7")
	if e != nil {
		return e
	}
	binding := filepath.Join(dir, "keyring.node")
	if e = unpackOne(keyring, "tar.gz", "package/keyring.linux-arm64-gnu.node", binding); e != nil {
		return e
	}
	if e = sign(binding); e != nil {
		return e
	}
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	g, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer g.Close()
	tr := tar.NewReader(io.LimitReader(g, 1000<<20))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		if h.Typeflag == tar.TypeReg && strings.HasPrefix(h.Name, "share/kimchi/") {
			if e = writeBundleMember(dir, h.Name, tr, h.Size); e != nil {
				return e
			}
		}
	}
}
