package main

import (
	"archive/tar"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/ulikunitz/xz"
)

// Corust only publishes a Linux x86-64 program. Run that unchanged
// with a package-local ARM64 user-mode emulator. No binfmt registration.
func installCorust(root, dir, archive string, p Package) error {
	const base = "https://deb.debian.org/debian/pool/main/"
	for _, dep := range []struct {
		url, hash string
		files     map[string]string
	}{
		{"q/qemu/qemu-user_10.0.13+ds-0+deb13u1+b1_arm64.deb", "17f2acc611daa751f17f264297f5263a05b452da0495a09672d8d1c3e27f32ad", map[string]string{"./usr/bin/qemu-x86_64": "program"}},
		{"g/glibc/libc6_2.41-12+deb13u6_amd64.deb", "e9bb3497fa0def62266ef6300d07ce830ef52d52922352723417d3719ef87f0e", map[string]string{
			"./usr/lib/x86_64-linux-gnu/ld-linux-x86-64.so.2": "x64/ld-linux-x86-64.so.2",
			"./usr/lib/x86_64-linux-gnu/libc.so.6":            "x64/libc.so.6",
			"./usr/lib/x86_64-linux-gnu/libm.so.6":            "x64/libm.so.6",
			"./usr/lib/x86_64-linux-gnu/libnss_files.so.2":    "x64/libnss_files.so.2",
			"./usr/lib/x86_64-linux-gnu/libnss_dns.so.2":      "x64/libnss_dns.so.2",
		}},
		{"g/gcc-14/libgcc-s1_14.2.0-19_amd64.deb", "3c71917b490d1a17aed43196a2787a256ecf060526cdb20216a74bedc061b150", map[string]string{"./usr/lib/x86_64-linux-gnu/libgcc_s.so.1": "x64/libgcc_s.so.1"}},
	} {
		file, e := cached(root, base+dep.url, dep.hash)
		if e != nil {
			return e
		}
		if e = unpackDebian(file, dir, dep.files); e != nil {
			return e
		}
	}
	// QEMU checks the guest loader's executable bit before mapping it.
	if e := os.Chmod(filepath.Join(dir, "x64", "ld-linux-x86-64.so.2"), 0755); e != nil {
		return e
	}
	target := filepath.Join(dir, "program")
	if e := adaptQEMU(target); e != nil {
		return e
	}
	if e := sign(target); e != nil {
		return e
	}
	return unpackOne(archive, "tar.gz", p.RelativeFilePath, filepath.Join(dir, "x64", "agent"))
}

// The statically linked GNU libc probes clone3. Select its own legacy
// clone path by returning the usual ENOSYS for this unsupported syscall.
func adaptQEMU(file string) error {
	const before = "11ce94da0fa2cab50329bf3e79017b28e209f1b7270b1fb1c6ed638f8473c99e"
	const after = "3e0aac52251838735eebf3d335272c82739410601c13708bc9878ab0a9107794"
	const pos = 0x54a3f0
	if sum, e := digest(file); e != nil || sum != before {
		return errors.New("QEMU 文件不匹配")
	}
	data, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	if binary.LittleEndian.Uint32(data[pos-4:]) != 0xd2803668 || binary.LittleEndian.Uint32(data[pos:]) != 0xd4000001 {
		return errors.New("QEMU clone3 调用位置不匹配")
	}
	binary.LittleEndian.PutUint32(data[pos:], 0x928004a0)
	if e = os.WriteFile(file, data, 0600); e != nil {
		return e
	}
	if sum, e := digest(file); e != nil || sum != after {
		return errors.New("QEMU 适配版本校验失败")
	}
	return nil
}

func unpackDebian(file, dir string, want map[string]string) error {
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	offset, e := debDataOffset(f)
	if e != nil {
		return e
	}
	if _, e = f.Seek(offset, 0); e != nil {
		return e
	}
	x, e := xz.NewReader(f)
	if e != nil {
		return e
	}
	r := tar.NewReader(io.LimitReader(x, 1500<<20))
	for len(want) > 0 {
		h, e := r.Next()
		if e != nil {
			return e
		}
		if dst, ok := want[h.Name]; ok {
			if h.Typeflag != tar.TypeReg {
				return errors.New("无效运行库成员")
			}
			if e = copyEntry(r, filepath.Join(dir, dst), 60<<20, 0600); e != nil {
				return e
			}
			delete(want, h.Name)
		}
	}
	return nil
}
