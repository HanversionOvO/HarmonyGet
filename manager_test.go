package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sample(t *testing.T) Package {
	t.Helper()
	c, err := decode(embedded)
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.selectPackage("codex", "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestCatalog(t *testing.T) {
	c, err := decode(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for alias, cmd := range map[string]string{"OpenAI.Codex": "codex", "claude-code": "claude", "antigravity": "agy", "AGY": "agy"} {
		p, e := c.selectPackage(alias, "")
		if e != nil || p.Command != cmd {
			t.Fatalf("%s: %v", alias, e)
		}
		s := launcher(p, "/tmp/test")
		for _, v := range []string{"readlink", "--dangerously", "--yolo", "--full-auto", "harmonybrew", "LD_LIBRARY_PATH="} {
			if strings.Contains(s, v) {
				t.Errorf("unexpected %s", v)
			}
		}
	}
	if _, e := c.selectPackage("code", ""); e == nil {
		t.Fatal("partial install name")
	}
}
func TestUntrustedManifests(t *testing.T) {
	for _, edit := range []func(*Package){
		func(p *Package) { p.Command = "../evil" },
		func(p *Package) { p.RelativeFilePath = "../../bin/evil" },
		func(p *Package) { p.InstallerUrl = "https://github.com/attacker/repo/x" },
		func(p *Package) { p.InstallerSha256 = "not-a-hash" },
		func(p *Package) { p.PackageIdentifier = "Other.Tool" },
		func(p *Package) { p.PackageVersion = "1;echo" },
		func(p *Package) { p.PackageName = "bad\x1b[0m" },
		func(p *Package) { p.Runtime = "custom" },
	} {
		p := sample(t)
		edit(&p)
		if p.validate() == nil {
			t.Errorf("unsafe package %#v", p)
		}
	}
	if _, e := decode(append(embedded, '{')); e == nil {
		t.Fatal("trailing data")
	}
}
func TestVersionAndRevisionOrder(t *testing.T) {
	p, q := sample(t), sample(t)
	p.PackageVersion = "1.10.0"
	q.PackageVersion = "1.9.99"
	if !p.newer(q) {
		t.Fatal("numeric version order")
	}
	q = p
	q.PackageRevision++
	if !q.newer(p) || p.newer(q) || p.newer(p) {
		t.Fatal("incorrect revision comparison")
	}
}
func TestTarExtraction(t *testing.T) {
	for _, kind := range []string{"ok", "missing", "duplicate", "symlink", "hardlink", "escape"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "test.tar.gz")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			z := gzip.NewWriter(f)
			a := tar.NewWriter(z)
			h := tar.Header{Name: "bin", Typeflag: tar.TypeReg, Mode: 0777, Size: 4}
			switch kind {
			case "missing":
				h.Name = "../outer"
			case "symlink":
				h.Typeflag = tar.TypeSymlink
				h.Linkname = "/etc/passwd"
				h.Size = 0
			case "hardlink":
				h.Typeflag = tar.TypeLink
				h.Linkname = "outside"
				h.Size = 0
			}
			for i := 0; i < 2; i++ {
				if e := a.WriteHeader(&h); e != nil {
					t.Fatal(e)
				}
				if h.Size > 0 {
					if _, e := a.Write([]byte("data")); e != nil {
						t.Fatal(e)
					}
				}
				if kind != "duplicate" {
					break
				}
			}
			for _, e := range []error{a.Close(), z.Close(), f.Close()} {
				if e != nil {
					t.Fatal(e)
				}
			}
			dst := "out"
			if kind == "escape" {
				dst = "../outer"
			}
			e := extract(path, root, map[string]string{"bin": dst})
			if (e == nil) != (kind == "ok") {
				t.Fatalf("%s: %v", kind, e)
			}
		})
	}
}
func fakeStage(root, dir string, p Package) error {
	r := receipt{p, map[string]string{}}
	for _, n := range files(p) {
		file := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return err
		}
		if e := os.WriteFile(file, []byte("mock"), 0755); e != nil {
			return e
		}
		hash, err := digest(file)
		if err != nil {
			return err
		}
		r.Files[n] = hash
	}
	data, e := json.Marshal(r)
	if e != nil {
		return e
	}
	return atomicFile(filepath.Join(dir, "receipt.json"), data, 0600)
}
func TestAtomicInstallAndUninstall(t *testing.T) {
	root, p := t.TempDir(), sample(t)
	other := filepath.Join(root, "personal")
	if e := os.WriteFile(other, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := activate(root, p, "", fakeStage); e != nil {
		t.Fatal(e)
	}
	old, r, e := installed(root, p)
	if e != nil || old == "" {
		t.Fatal(e)
	}
	if e = verify(old, r); e != nil {
		t.Fatal(e)
	}
	next := p
	next.PackageRevision++
	if e := activate(root, next, old, func(string, string, Package) error { return errors.New("failed launch") }); e == nil {
		t.Fatal("failed install activated")
	}
	if d, _, e := installed(root, p); e != nil || d != old {
		t.Fatalf("old version lost %v", e)
	}
	if e := activate(root, next, old, fakeStage); e != nil {
		t.Fatal(e)
	}
	current, r, e := installed(root, next)
	if e != nil || current == old || r.PackageRevision != next.PackageRevision {
		t.Fatal("upgrade failed")
	}
	if e = os.WriteFile(filepath.Join(current, "run"), []byte("changed"), 0700); e != nil {
		t.Fatal(e)
	}
	if verify(current, r) == nil {
		t.Error("changed launcher accepted")
	}
	if _, e = manage(root, "uninstall", next, false); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Lstat(alias(root, p)); !os.IsNotExist(e) {
		t.Fatal("alias still present")
	}
	if _, e = os.Stat(other); e != nil {
		t.Fatal(e)
	}
}
func TestForeignCommand(t *testing.T) {
	root, p := t.TempDir(), sample(t)
	foreign := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Dir(alias(root, p)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, alias(root, p)); err != nil {
		t.Fatal(err)
	}
	if _, e := manage(root, "uninstall", p, false); e == nil {
		t.Error("accepted foreign symlink")
	}
	if err := activate(root, p, "", fakeStage); err == nil {
		t.Error("replaced foreign symlink")
	}
}
func TestShellenv(t *testing.T) {
	for _, shell := range []string{"sh", "bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			binary, e := exec.LookPath(shell)
			if e != nil {
				t.Skip("shell unavailable")
			}
			root := filepath.Join(t.TempDir(), "test's $(false) folder")
			start := "/usr/bin:" + root + "/bin:/bin"
			out, e := shellenv(root, shell, start)
			if e != nil {
				t.Fatal(e)
			}
			script := out + out + `printf '%s\n%s\n%s' "$HARMONYGET_HOME" "$HARMONYGET_PREFIX" "$PATH"`
			cmd := exec.Command(binary, "-c", script)
			cmd.Env = []string{"HOME=" + root, "PATH=" + start}
			got, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("shell failed %s %v", got, e)
			}
			if want := root + "\n" + root + "\n" + root + "/bin:/usr/bin:/bin"; string(got) != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
}
func TestCLI(t *testing.T) {
	for _, args := range [][]string{{"uninstall", "--all"}, {"upgrade", "codex", "--all"}, {"install", "--id"}, {"install", "a", "b"}, {"verify", "--force"}} {
		if _, e := parse(args); e == nil {
			t.Error("bad option accepted", args)
		}
	}
}

func TestLauncherWithoutDesktopTools(t *testing.T) {
	p := sample(t)
	dir := filepath.Join(t.TempDir(), "agent's $(false) folder")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, p.Command), []byte("#!/bin/sh\necho -n \"$5\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(dir, "run")
	if err := os.WriteFile(run, []byte(launcher(p, dir)), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(run, "argument with spaces")
	cmd.Env = []string{"PATH=/nonexistent"}
	if b, e := cmd.CombinedOutput(); e != nil || string(b) != "argument with spaces" {
		t.Fatalf("launcher %q %v", b, e)
	}
}

func TestAgentCompanions(t *testing.T) {
	c, err := decode(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.newest() {
		if p.portable() {
			continue
		}
		names := strings.Join(files(p), ",")
		if p.Command == "codex" {
			if !strings.Contains(names, "codex-code-mode-host") || p.RelativeFilePath != "bin/codex" {
				t.Fatal(names)
			}
		} else {
			if !strings.Contains(names, "shell/bash") || !strings.Contains(launcher(p, "test"), "SHELL=") {
				t.Fatal(names)
			}
		}
	}
	unknown := filepath.Join(t.TempDir(), "unknown")
	if err := os.WriteFile(unknown, []byte("unknown"), 0600); err != nil {
		t.Fatal(err)
	}
	if adaptAgy(unknown) == nil {
		t.Fatal("unrecognized executable")
	}
	if b, _ := os.ReadFile(unknown); string(b) != "unknown" {
		t.Fatal("modified unknown input")
	}
}

func TestCodexSystemTrust(t *testing.T) {
	p := sample(t)
	dir := filepath.Join(t.TempDir(), "test's dir")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(dir, "roots.pem")
	alternate := filepath.Join(dir, "fallback.pem")
	for _, file := range []string{candidate, alternate} {
		if err := os.WriteFile(file, []byte("test root file path"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	script := launcher(p, dir)
	script = strings.Replace(script, "/system/etc/ssl/certs/cacert.pem", shellQuote(alternate), 1)
	script = strings.Replace(script, "/etc/ssl/certs/cacert.pem", shellQuote(candidate), 1)
	run := filepath.Join(dir, "run")
	if err := os.WriteFile(run, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte("#!/bin/sh\necho \"${CODEX_CA_CERTIFICATE:-}|${SSL_CERT_FILE:-}|${SSL_CERT_DIR:-}\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	check := func(want string, env ...string) {
		t.Helper()
		cmd := exec.Command(run, "--version")
		cmd.Env = append([]string{"PATH=/no/external/tools"}, env...)
		if b, e := cmd.CombinedOutput(); e != nil || strings.TrimSpace(string(b)) != want {
			t.Fatalf("got %q (%v), want %q", b, e, want)
		}
	}
	check(candidate + "||")
	check(candidate+"||", "SSL_CERT_FILE=", "CODEX_CA_CERTIFICATE=")
	check("/custom.pem||", "CODEX_CA_CERTIFICATE=/custom.pem")
	check("|/my.pem|", "SSL_CERT_FILE=/my.pem")
	check("||/my/certs", "SSL_CERT_DIR=/my/certs")
	if err := os.Remove(candidate); err != nil {
		t.Fatal(err)
	}
	check(alternate + "||")
	if err := os.Remove(alternate); err != nil {
		t.Fatal(err)
	}
	check("||")
}

func TestCodexCompatibility(t *testing.T) {
	p := sample(t)
	for _, part := range []string{"shell/bash", "codex-code-mode-host"} {
		if !strings.Contains(strings.Join(files(p), ","), part) {
			t.Fatal("missing companion", part)
		}
	}
	legacy := p
	legacy.PackageRevision = 3
	if legacy.needsBash() || strings.Contains(strings.Join(files(legacy), ","), "shell/bash") {
		t.Fatal("changed legacy receipts")
	}
	f := filepath.Join(t.TempDir(), "unknown")
	if err := os.WriteFile(f, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if adaptCodex(f) == nil {
		t.Fatal("accepted unsupported Codex")
	}
	if b, e := os.ReadFile(f); e != nil || string(b) != "untouched" {
		t.Fatal("changed unknown executable")
	}
	command := launcher(p, "/test/dir")
	for _, arg := range []string{"danger-full-access", "--no-sandbox", "--sandbox", "--ask-for-approval", "--dangerously", "--yolo"} {
		if strings.Contains(command, arg) {
			t.Fatal("launcher overrode tool policy", arg)
		}
	}
}

func TestHarnessInventory(t *testing.T) {
	c, err := decode(embedded)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.newest()) != 50 {
		t.Fatalf("unexpected harness count %d", len(c.newest()))
	}
	seen := map[string]bool{}
	for _, p := range c.newest() {
		if seen[p.Harness] || seen["cmd/"+p.Command] {
			t.Fatal("duplicate", p.Harness)
		}
		seen[p.Harness] = true
		seen["cmd/"+p.Command] = true
		if !p.available() {
			if result(p, "available").Status != "unavailable" || p.InstallerUrl != "" || p.Notes == "" {
				t.Fatal(p.Harness)
			}
			continue
		}
		if p.portable() {
			p.InstallerUrl = "https://invalid.example/changed"
			if p.validate() == nil {
				t.Fatal(p.Harness)
			}
		}
	}
}
func TestUpgradeThreeEntrySource(t *testing.T) {
	d := t.TempDir()
	c, _ := decode(embedded)
	var old catalog
	old.SchemaVersion = 1
	for _, p := range c.Packages {
		if !p.portable() {
			p.PackageRevision--
			old.Packages = append(old.Packages, p)
		}
	}
	data, _ := json.Marshal(old)
	if e := os.WriteFile(filepath.Join(d, "catalog.json"), data, 0600); e != nil {
		t.Fatal(e)
	}
	upgraded, e := source(d, false)
	if e != nil || len(upgraded.newest()) != 50 {
		t.Fatal(e)
	}
}
