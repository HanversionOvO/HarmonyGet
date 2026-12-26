package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// For the version-pinned, self-contained JBR and Python distributions,
// install only regular members below their selected application prefix.
// Do not reproduce links, owners, modes or device files from archives.
func writeBundleMember(dir, name string, src io.Reader, size int64) error {
	if !filepath.IsLocal(name) || filepath.Clean(name) != name || strings.Contains(name, "\\") || size > 512<<20 || size < 0 {
		return fmt.Errorf("invalid bundle member %q", name)
	}
	dst := filepath.Join(dir, name)
	r := bufio.NewReader(src)
	magic, _ := r.Peek(20)
	native := len(magic) == 20 && string(magic[:4]) == "\x7fELF"
	if native && (magic[4] != 2 || magic[5] != 1 || binary.LittleEndian.Uint16(magic[18:]) != 183) {
		return fmt.Errorf("wrong ELF architecture %s", name)
	}
	if err := copyEntry(r, dst, size, 0600); err != nil {
		return err
	}
	if fi, err := os.Stat(dst); err != nil || fi.Size() != size {
		return errors.New("truncated package member")
	}
	if native {
		return sign(dst)
	}
	return nil
}
func installJava(dir, file string) error {
	z, e := zip.OpenReader(file)
	if e != nil {
		return e
	}
	defer z.Close()
	var total uint64
	for _, m := range z.File {
		if !m.Mode().IsRegular() || !strings.HasPrefix(m.Name, "junie-app/lib/") {
			continue
		}
		if m.UncompressedSize64 > 512<<20 {
			return errors.New("invalid JBR member")
		}
		total += m.UncompressedSize64
		if total > 1400<<20 {
			return errors.New("JBR exceeds size limit")
		}
		in, e := m.Open()
		if e != nil {
			return e
		}
		name := strings.TrimPrefix(m.Name, "junie-app/lib/")
		e = writeBundleMember(filepath.Join(dir, "jbr"), name, in, int64(m.UncompressedSize64))
		in.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
func unpackInternal(dir, file string) error {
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
	tr := tar.NewReader(io.LimitReader(g, 1600<<20))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag != tar.TypeReg || !strings.HasPrefix(name, "_internal/") {
			continue
		}
		if e = writeBundleMember(dir, name, tr, h.Size); e != nil {
			return e
		}
	}
}

// PyInstaller one-file applications normally unpack native modules into
// a different temporary folder each run. Convert to a regular onedir
// bundle so every ELF can be signed once, before it is ever executed.
// Keep the bootloader, embedded Python bytecode and ELF layout unchanged.
func expandPyInstaller(dir string) error {
	file := filepath.Join(dir, "program")
	raw, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	end := bytes.LastIndex(raw, []byte("MEI\x0c\x0b\x0a\x0b\x0e"))
	if end < 0 || end+88 > len(raw) {
		return errors.New("missing PyInstaller cookie")
	}
	read := func(n int) int { return int(binary.BigEndian.Uint32(raw[n : n+4])) }
	start := end + 88 - read(end+8)
	toc := start + read(end+12)
	limit := toc + read(end+16)
	if start < 0 || toc <= start || limit != end {
		return errors.New("invalid PyInstaller bounds")
	}
	internal := filepath.Join(dir, "_internal")
	copied := map[string]bool{}
	aliases := map[string]string{}
	keep := []byte{}
	total := 0
	for pos := toc; pos < limit; {
		if limit-pos < 19 {
			return errors.New("invalid table")
		}
		n := read(pos)
		offset := start + read(pos+4)
		packed := read(pos + 8)
		size := read(pos + 12)
		if n < 19 || pos+n > limit || offset+packed > toc {
			return errors.New("invalid member bounds")
		}
		name := string(bytes.TrimRight(raw[pos+18:pos+n], "\x00"))
		kind := raw[pos+17]
		if kind == 'b' || kind == 'x' || kind == 'Z' || kind == 'n' {
			total += size
			if total > 1800<<20 || !filepath.IsLocal(name) || filepath.Clean(name) != name {
				return errors.New("invalid payload")
			}
			var src io.Reader = bytes.NewReader(raw[offset : offset+packed])
			var zipReader io.ReadCloser
			if raw[pos+16] != 0 {
				zipReader, e = zlib.NewReader(src)
				if e != nil {
					return e
				}
				src = zipReader
			}
			if kind == 'n' {
				data, err := io.ReadAll(io.LimitReader(src, 4096))
				if err != nil {
					return err
				}
				aliases[name] = filepath.Join(filepath.Dir(name), string(bytes.TrimRight(data, "\x00")))
			} else {
				e = writeBundleMember(internal, name, src, int64(size))
				copied[name] = true
			}
			if zipReader != nil {
				zipReader.Close()
			}
			if e != nil {
				return e
			}
		} else {
			keep = append(keep, raw[pos:pos+n]...)
		}
		pos += n
	}
	for name, target := range aliases {
		if !copied[target] {
			return fmt.Errorf("unresolved bundled library %s", name)
		}
		in, err := os.Open(filepath.Join(internal, target))
		if err != nil {
			return err
		}
		err = copyEntry(in, filepath.Join(internal, name), 512<<20, 0700)
		in.Close()
		if err != nil {
			return err
		}
	}
	clear(raw[toc:limit])
	copy(raw[toc:limit], keep)
	binary.BigEndian.PutUint32(raw[end+16:], uint32(len(keep)))
	return os.WriteFile(file, raw, 0600)
}
