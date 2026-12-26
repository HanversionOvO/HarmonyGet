package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/andybalholm/brotli"
	"github.com/ulikunitz/xz"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The additional packages are pinned as complete, reviewed recipes. A network
// source cannot introduce new aliases, launchers, member names or dependencies.
var reviewed = func() map[string]Package {
	var built catalog
	if err := json.Unmarshal(embedded, &built); err != nil {
		panic(err)
	}
	out := make(map[string]Package)
	for _, p := range built.Packages {
		out[p.PackageIdentifier] = p
	}
	return out
}()

func (p Package) portable() bool  { _, legacy := policies[p.PackageIdentifier]; return !legacy }
func (p Package) available() bool { return p.InstallerType != "unavailable" }
func (p Package) validatePortable() error {
	ref, ok := reviewed[p.PackageIdentifier]
	if !ok || ref != p || p.Architecture != "arm64" || p.Harness == "" || p.Command == "" || filepath.Base(p.Command) != p.Command {
		return errors.New("需要与客户端内置清单完全匹配的适配包")
	}
	if !p.available() {
		if p.Notes == "" || p.InstallerUrl != "" {
			return errors.New("缺少适配状态")
		}
		return nil
	}
	if !(versionRE.MatchString(p.PackageVersion) || p.Harness == "deepseek" && p.PackageVersion == "0.3.0-rc.5") || !hashRE.MatchString(p.InstallerSha256) || !filepath.IsLocal(p.RelativeFilePath) || !strings.HasPrefix(p.InstallerUrl, "https://") {
		return errors.New("适配清单字段异常")
	}
	return nil
}
func copyEntry(src io.Reader, dst string, max int64, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_EXCL|os.O_CREATE|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, max+1))
	e := out.Close()
	if err != nil {
		return err
	}
	if n > max {
		return errors.New("解包文件过大")
	}
	return e
}
func tarMember(r io.Reader, member, dest string, br bool) error {
	tr := tar.NewReader(io.LimitReader(r, 1400<<20))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if strings.TrimPrefix(h.Name, "./") != strings.TrimPrefix(member, "./") {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size <= 0 {
			return errors.New("无效归档成员")
		}
		var in io.Reader = tr
		if br {
			in = brotli.NewReader(tr)
		}
		return copyEntry(in, dest, 800<<20, 0600)
	}
	return fmt.Errorf("缺少 %s", member)
}
func unpackOne(file, format, member, dst string) error {
	if format == "zip" {
		z, e := zip.OpenReader(file)
		if e != nil {
			return e
		}
		defer z.Close()
		for _, item := range z.File {
			if item.Name == member && item.Mode().IsRegular() {
				in, err := item.Open()
				if err != nil {
					return err
				}
				defer in.Close()
				return copyEntry(in, dst, 800<<20, 0600)
			}
		}
		return errors.New("ZIP 中未找到程序")
	}
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	if format == "file" {
		return copyEntry(f, dst, 800<<20, 0600)
	}
	if format == "tar.bz2" {
		return tarMember(bzip2.NewReader(f), member, dst, false)
	}
	g, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer g.Close()
	return tarMember(g, member, dst, format == "tar.br")
}

// Read only the selected shared object from each pinned Debian archive.
// No package scripts, package manager or system installation is involved.
func sharedLibraries(root, dir, runtime string) error {
	for _, lib := range []struct{ url, sum, member, name string }{
		{"g/glibc/libc6_2.41-12+deb13u6_arm64.deb", "ebcfd639bfc151e63d4826ea573aebc2a1cda2e0558b544fe712ea0fbd58ac30", "libutil.so.1", "libutil.so.1"},
		{"g/gcc-14/libgcc-s1_14.2.0-19_arm64.deb", "1108bc87879833d6d9a145f22a4a15cddb34e065b4b5f4b97bee586adbac2851", "libgcc_s.so.1", "libgcc_s.so.1"},
		{"g/gcc-14/libstdc++6_14.2.0-19_arm64.deb", "6669b0c52a2e7c6af9adfdabce3ff6e286065cdfbc7b85280862b5f799daebee", "libstdc++.so.6.0.33", "libstdc++.so.6"},
		{"z/zlib/zlib1g_1.3.dfsg+really1.3.1-1+deb13u1_arm64.deb", "0e41b3d7ad8ad7fcd36dd4d61ca91a70018478fc4af652e044f4be770784ddff", "libz.so.1.3.1", "libz.so.1"},
	} {
		if lib.name == "libutil.so.1" && runtime != "python-dir" && runtime != "pyinstaller" && runtime != "python" && runtime != "interp" {
			continue
		}
		file, e := cached(root, "https://deb.debian.org/debian/pool/main/"+lib.url, lib.sum)
		if e != nil {
			return e
		}
		data, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		i := bytes.Index(data, []byte("data.tar.xz"))
		if i < 8 || i+60 >= len(data) {
			return errors.New("无效运行库归档")
		}
		stream, e := xz.NewReader(bytes.NewReader(data[i+60:]))
		if e != nil {
			return e
		}
		dest := filepath.Join(dir, "lib", lib.name)
		if e = tarMember(stream, "usr/lib/aarch64-linux-gnu/"+lib.member, dest, false); e != nil {
			return e
		}
		if e = sign(dest); e != nil {
			return e
		}
	}
	return nil
}

// Programs which re-execute themselves must see their own executable in
// /proc/self/exe. Set the private interpreter and library path before signing.
func setInterpreter(root, dir, target string) error {
	file, e := cached(root, "https://github.com/NixOS/patchelf/releases/download/0.19.3/patchelf-0.19.3-aarch64.tar.gz", "2281dd071995b449b9ce7c53c71d6d56ec3a280ae1cc66b779442abf624f7c10")
	if e != nil {
		return e
	}
	exe := filepath.Join(dir, "patchelf")
	if e = unpackOne(file, "tar.gz", "bin/patchelf", exe); e != nil {
		return e
	}
	defer os.Remove(exe)
	if e = sign(exe); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	lib := filepath.Join(dir, "lib")
	cmd := exec.CommandContext(ctx, exe, "--set-interpreter", filepath.Join(lib, "ld-linux-aarch64.so.1"), "--set-rpath", lib, target)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin:/system/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("无法设置私有动态加载器 %w %s", err, out)
	}
	return nil
}

func portableLauncher(p Package, dir string) string {
	head := "#!/bin/sh\nset -eu\ndir=" + shellQuote(dir) + "\n" + `case "${TMPDIR:-}" in ""|/storage/*) if [ -w /tmp ]; then export TMPDIR=/tmp; fi ;; esac
if [ -z "${SSL_CERT_FILE:-}${SSL_CERT_DIR:-}" ]; then
 for file in /etc/ssl/certs/cacert.pem /system/etc/ssl/certs/cacert.pem; do
   if [ -r "$file" ]; then export SSL_CERT_FILE="$file";break;fi
 done
fi
`
	switch p.Harness {
	case "kimchi":
		head += `export NAPI_RS_NATIVE_LIBRARY_PATH="$dir/keyring.node"
export PI_PACKAGE_DIR="$dir/share/kimchi"
`
	case "corust-agent":
		return head + `export GLIBC_TUNABLES=glibc.pthread.rseq=0
exec "$dir/program" "$dir/x64/ld-linux-x86-64.so.2" --library-path "$dir/x64" "$dir/x64/agent" "$@"
`
	case "copilot":
		head += `export XDG_CACHE_HOME="$dir/cache" COPILOT_AUTO_UPDATE=false
export LD_LIBRARY_PATH="$dir/lib"
`
	case "vtcode":
		head += "if [ \"${1:-}\" = acp ]; then export VT_ACP_ENABLED=1; fi\n"
	case "opencode":
		head += "export OPENCODE_DISABLE_AUTOUPDATE=1\n"
	case "deveco":
		head += "export DEVECO_DISABLE_AUTOUPDATE=1\n"
	}
	if p.Runtime == "node" {
		return head + `export PATH="$dir/bin:${PATH:-/usr/bin:/bin}"
exec "$dir/bin/node" "$dir/app/"` + shellQuote(p.RelativeFilePath) + ` "$@"
`
	}
	if p.Runtime == "python" {
		return head + `export PYTHONDONTWRITEBYTECODE=1 PYTHONHOME="$dir/python" PYTHONPATH="$dir/site"
export LD_LIBRARY_PATH="$dir/lib:$dir/python/lib"
exec "$dir/lib/ld-linux-aarch64.so.1" --library-path "$LD_LIBRARY_PATH" "$dir/python/bin/python3.12" "$dir/program" "$@"
`
	}
	if p.Runtime == "java" {
		return head + `jre="$dir/jbr/runtime"
exec "$dir/lib/ld-linux-aarch64.so.1" --library-path "$dir/lib:$jre/lib:$jre/lib/server" "$jre/bin/java" -Xmx512m -Djpackage.app-version=4327.12 --enable-native-access=ALL-UNNAMED -classpath "$dir/jbr/app/junie-release-4327.12-linux-aarch64.jar" com.intellij.ml.llm.matterhorn.ej.app.cli.standalone.MainKt "$@"
`
	}
	if p.Runtime == "python-dir" || p.Runtime == "pyinstaller" {
		return head + `export LD_LIBRARY_PATH="$dir/lib:$dir/_internal"
exec "$dir/lib/ld-linux-aarch64.so.1" --library-path "$LD_LIBRARY_PATH" "$dir/program" "$@"
`
	}
	if p.Runtime == "cortex" {
		return head + `exec "$dir/lib/ld-linux-aarch64.so.1" --library-path "$dir/lib" "$dir/program" "$dir/app/cortex.js" "$@"
`
	}
	if p.Runtime == "bun" {
		return head + `exec "$dir/lib/ld-linux-aarch64.so.1" --library-path "$dir/lib" "$dir/program" "$dir/app/dist/cli.js" "$@"
`
	}
	if p.Runtime == "gnu" {
		return head + `exec "$dir/lib/ld-linux-aarch64.so.1" --inhibit-cache --library-path "$dir/lib" "$dir/program" "$@"
`
	}
	return head + `exec "$dir/program" "$@"
`
}
func preparePortable(root, dir string, p Package) error {
	if !p.available() {
		return errors.New(p.Notes)
	}
	file, err := cached(root, p.InstallerUrl, p.InstallerSha256)
	if err != nil {
		return err
	}
	program := filepath.Join(dir, "program")
	if p.Runtime != "static" && p.Runtime != "ohos" && p.Runtime != "qemu-x64" {
		if err = addRuntime(root, dir); err != nil {
			return err
		}
		if err = sharedLibraries(root, dir, p.Runtime); err != nil {
			return err
		}
	}
	if p.Runtime == "qemu-x64" {
		if err = installCorust(root, dir, file, p); err != nil {
			return err
		}
	} else if p.Runtime == "python" {
		if err = installPython(root, dir, p); err != nil {
			return err
		}
	} else if p.Runtime == "java" {
		if err = installJava(dir, file); err != nil {
			return err
		}
	} else if p.Runtime == "node" || p.Runtime == "bun" || p.Runtime == "cortex" {
		if err = installJS(root, dir, p, file); err != nil {
			return err
		}
	} else {
		if err = unpackOne(file, p.InstallerType, p.RelativeFilePath, program); err != nil {
			return err
		}
		if p.Harness == "codewhale" {
			if err = adaptCodeWhale(program); err != nil {
				return err
			}
		}
		if p.Harness == "kimchi" {
			if err = prepareKimchi(root, dir, file, program); err != nil {
				return err
			}
		}
		if p.Runtime == "python-dir" {
			if err = unpackInternal(dir, file); err != nil {
				return err
			}
		}
		if p.Runtime == "pyinstaller" {
			if err = expandPyInstaller(dir); err != nil {
				return err
			}
		}
		if p.Runtime == "interp" {
			if err = setInterpreter(root, dir, program); err != nil {
				return err
			}
		}
		if p.Runtime == "ohos" {
			err = os.Chmod(program, 0755)
		} else {
			err = sign(program)
		}
		if err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(dir, "run"), []byte(portableLauncher(p, dir)), 0755); err != nil {
		return err
	}
	if p.Harness == "copilot" {
		if err = prepareCopilot(dir); err != nil {
			return err
		}
	}
	if err = smoke(dir, p); err != nil {
		return err
	}
	rec := receipt{p, map[string]string{}}
	if err = filepath.WalkDir(dir, func(name string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(dir, name)
		if e != nil {
			return e
		}
		rec.Files[rel], e = digest(name)
		return e
	}); err != nil {
		return err
	}
	data, e := json.MarshalIndent(rec, "", "  ")
	if e != nil {
		return e
	}
	return atomicFile(filepath.Join(dir, "receipt.json"), data, 0600)
}

func verifyPortable(dir string, r receipt) error {
	if !r.available() || r.Files["run"] == "" || (r.Runtime != "java" && r.Files["program"] == "") || (r.Runtime == "java" && r.Files["jbr/runtime/bin/java"] == "") {
		return errors.New("安装记录不完整")
	}
	for name, checksum := range r.Files {
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || !hashRE.MatchString(checksum) {
			return errors.New("清单文件名或摘要无效")
		}
		actual, e := digest(filepath.Join(dir, name))
		if e != nil {
			return e
		}
		if actual != checksum {
			return fmt.Errorf("%s 的 %s 校验失败", r.PackageIdentifier, name)
		}
	}
	return nil
}

// Some ACP-only adapters have no --version. Probe the documented
// initialization message without opening a session or contacting a model.
func smokeACP(dir string) error {
	home, e := os.MkdirTemp(dir, ".test-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "run"))
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "LANG=en_US.UTF-8", "PATH=/bin:/usr/bin:/system/bin", "SHELL=/usr/bin/zsh"}
	input, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	defer func() { input.Close(); cancel(); cmd.Wait() }()
	if _, e = fmt.Fprintln(input, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{}}}`); e != nil {
		return e
	}
	decoder := json.NewDecoder(io.LimitReader(out, 2<<20))
	for {
		var msg struct {
			ID     int
			Result struct{ ProtocolVersion int }
		}
		if e = decoder.Decode(&msg); e != nil {
			return fmt.Errorf("ACP 初始化失败 %w", e)
		}
		if msg.ID == 1 && msg.Result.ProtocolVersion == 1 {
			return nil
		}
	}
}

func debDataOffset(f *os.File) (int64, error) {
	b, e := io.ReadAll(io.LimitReader(f, 1<<20))
	if e != nil {
		return 0, e
	}
	i := bytes.Index(b, []byte("data.tar.xz"))
	if i < 8 || i+60 >= len(b) {
		return 0, errors.New("无效运行库归档")
	}
	return int64(i + 60), nil
}
