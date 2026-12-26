package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type receipt struct {
	Package
	Files map[string]string
}

func lock(root string) (func(), error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("不能锁定安装目录，请检查是否有其他安装任务 %w", err)
	}
	return func() { f.Close() }, nil
}
func alias(root string, p Package) string { return filepath.Join(root, "bin", p.Command) }
func files(p Package) []string {
	names := []string{"run", p.Command}
	if p.PackageRevision >= 3 {
		if p.Command == "codex" {
			names = append(names, "codex-code-mode-host")
		}
		if p.needsBash() {
			names = append(names, "shell/bash", "shell/BASH-COPYING", "shell/MUSL-COPYRIGHT")
		}
	}
	if p.Runtime == "hg-glibc" {
		for _, name := range runtimeLibs {
			names = append(names, filepath.Join("lib", name))
		}
	}
	return names
}

// The alias is the commit point. Its target includes the installed receipt.
func installed(root string, p Package) (string, receipt, error) {
	var r receipt
	link := alias(root, p)
	path, err := os.Readlink(link)
	if errors.Is(err, os.ErrNotExist) {
		return "", r, nil
	}
	if err != nil {
		return "", r, fmt.Errorf("保留非托管文件 %q: %w", link, err)
	}
	dir := filepath.Dir(path)
	parent := filepath.Join(root, "packages", p.PackageIdentifier)
	if filepath.Base(path) != "run" || filepath.Dir(dir) != parent || filepath.Clean(path) != path {
		return "", r, fmt.Errorf("拒绝管理外部链接 %q", link)
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", r, fmt.Errorf("安装目录已损坏 %q", dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, "receipt.json"))
	if err != nil {
		return "", r, err
	}
	if json.Unmarshal(data, &r) != nil || r.Package.validate() != nil || r.PackageIdentifier != p.PackageIdentifier || !strings.HasPrefix(filepath.Base(dir), r.tag()+"-") {
		return "", r, fmt.Errorf("无效安装记录 %q", link)
	}
	return dir, r, nil
}
func verify(dir string, r receipt) error {
	if r.Package.portable() {
		return verifyPortable(dir, r)
	}
	for _, name := range files(r.Package) {
		sum, err := digest(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if sum != r.Files[name] {
			return fmt.Errorf("%s 的 %s 校验失败", r.PackageIdentifier, name)
		}
	}
	return nil
}

func smoke(dir string, p Package) error {
	if p.Harness == "corust-agent" || p.Harness == "amp" || p.Harness == "glm" {
		return smokeACP(dir)
	}
	home, err := os.MkdirTemp(dir, ".test-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "run"), "--version")
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "PATH=/usr/bin:/bin:/system/bin", "LANG=en_US.UTF-8", "SHELL=/usr/bin/zsh"}
	out, err := cmd.CombinedOutput()
	if len(out) > 500 {
		out = out[:500]
	}
	if err != nil {
		return fmt.Errorf("%s 启动失败 %w %s", p.Command, err, out)
	}
	if p.PackageRevision >= 3 {
		var checks []*exec.Cmd
		if p.Command == "codex" {
			checks = append(checks, exec.CommandContext(ctx, filepath.Join(dir, "codex-code-mode-host"), "--listen", "stdio"))
		}
		if p.needsBash() {
			checks = append(checks, exec.CommandContext(ctx, filepath.Join(dir, "shell/bash"), "--noprofile", "--norc", "-c", `test "$((6*7))" = 42`))
		}
		for _, verify := range checks {
			verify.Dir = home
			verify.Env = cmd.Env
			if output, e := verify.CombinedOutput(); e != nil {
				return fmt.Errorf("配套程序无法启动 %w %s", e, output)
			}
		}
	}
	if !strings.Contains(string(out), p.PackageVersion) {
		return fmt.Errorf("程序版本与清单不符 %q", out)
	}
	return nil
}
func stage(root, dir string, p Package) error {
	if p.portable() {
		return preparePortable(root, dir, p)
	}
	file, err := cached(root, p.InstallerUrl, p.InstallerSha256)
	if err != nil {
		return err
	}
	wanted := map[string]string{p.RelativeFilePath: p.Command}
	if p.Command == "codex" && p.PackageRevision >= 3 {
		wanted["bin/codex-code-mode-host"] = "codex-code-mode-host"
	}
	if err = extract(file, dir, wanted); err != nil {
		return err
	}
	if p.Command == "agy" && p.PackageRevision >= 4 {
		if err = adaptAgy(filepath.Join(dir, p.Command)); err != nil {
			return err
		}
	}
	if p.Command == "codex" && p.PackageRevision >= 5 {
		if err = adaptCodex(filepath.Join(dir, p.Command)); err != nil {
			return err
		}
	}
	for _, name := range wanted {
		if err = sign(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	if p.needsBash() {
		if err = addBash(root, dir, p); err != nil {
			return err
		}
	}
	if p.Runtime == "hg-glibc" {
		if err = addRuntime(root, dir); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(dir, "run"), []byte(launcher(p, dir)), 0755); err != nil {
		return err
	}
	if err = smoke(dir, p); err != nil {
		return err
	}
	r := receipt{p, map[string]string{}}
	for _, name := range files(p) {
		r.Files[name], err = digest(filepath.Join(dir, name))
		if err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return atomicFile(filepath.Join(dir, "receipt.json"), b, 0600)
}

// Stage in a new tree on the same filesystem. Only rename the command
// after signing, an isolated version check, and writing all checksums.
func activate(root string, p Package, old string, prepare func(string, string, Package) error) error {
	parent := filepath.Join(root, "packages", p.PackageIdentifier)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(parent, p.tag()+"-")
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(dir)
		}
	}()
	if err = prepare(root, dir, p); err != nil {
		return err
	}
	temp := filepath.Join(dir, ".link")
	if err = os.Symlink(filepath.Join(dir, "run"), temp); err != nil {
		return err
	}
	now, _, err := installed(root, p)
	if err != nil {
		return err
	}
	if old != now {
		return errors.New("安装期间命令入口发生变更")
	}
	if err = os.Rename(temp, alias(root, p)); err != nil {
		return err
	}
	committed = true
	if old != "" {
		return os.RemoveAll(old)
	}
	return nil
}
func manage(root, action string, p Package, force bool) (string, error) {
	if !p.available() {
		return "", errors.New(p.Notes)
	}
	dir, r, err := installed(root, p)
	if err != nil {
		return "", err
	}
	switch action {
	case "uninstall":
		if dir == "" {
			return "", errors.New("该包未由 HarmonyGet 安装")
		}
		if err = os.Remove(alias(root, p)); err != nil {
			return "", err
		}
		return "removed", os.RemoveAll(dir)
	case "verify":
		if dir == "" {
			return "", errors.New("未安装")
		}
		return "verified", verify(dir, r)
	case "upgrade":
		if dir == "" {
			return "", errors.New("未安装，请使用 install")
		}
		if !p.newer(r.Package) {
			return "current", nil
		}
	case "install":
		if !force && dir != "" {
			if r.tag() == p.tag() {
				return "installed", verify(dir, r)
			}
			return "", errors.New("已安装其他版本，请使用 upgrade 或 install --force")
		}
	}
	if runtime.GOARCH != "arm64" {
		return "", errors.New("仅支持 HarmonyOS PC ARM64")
	}
	return "installed", activate(root, p, dir, stage)
}
