package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func atomicFile(path string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Chmod(mode)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func digest(file string) (string, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("不是普通文件 %q", file)
	}
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cached(root, url, sha string) (string, error) {
	if !hashRE.MatchString(sha) {
		return "", errors.New("软件包缺少有效的 SHA-256")
	}
	dir := filepath.Join(root, "cache")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, sha+".tar.gz")
	if sum, e := digest(path); e == nil && sum == sha {
		return path, nil
	}
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	err = download(url, io.MultiWriter(f, h), 640<<20)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return "", errors.New("SHA-256 不一致，已取消安装")
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

// Only copy specifically named regular files to destinations chosen by
// the installer. Tar paths and permissions never dictate filesystem writes.
func extract(file, dir string, entries map[string]string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer z.Close()
	r := tar.NewReader(io.LimitReader(z, 1100<<20))
	seen := map[string]bool{}
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		dst, want := entries[h.Name]
		if !want {
			continue
		}
		if seen[h.Name] || !filepath.IsLocal(dst) || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > 800<<20 {
			return fmt.Errorf("拒绝无效归档条目 %q", h.Name)
		}
		seen[h.Name] = true
		path := filepath.Join(dir, dst)
		out, e := os.OpenFile(path, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = io.CopyN(out, r, h.Size)
		if e2 := out.Close(); e == nil {
			e = e2
		}
		if e != nil {
			return e
		}
	}
	if len(seen) != len(entries) {
		return errors.New("归档缺少所需文件")
	}
	return nil
}
func sign(file string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	tool := filepath.Join(filepath.Dir(exe), "../libexec/hg-sign")
	cmd := exec.Command(tool, file)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("鸿蒙 ELF 签名失败 %w %s", err, out)
	}
	return os.Chmod(file, 0755)
}
