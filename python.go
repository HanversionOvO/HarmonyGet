package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const pythonURL = "https://github.com/astral-sh/python-build-standalone/releases/download/20261215/cpython-3.12.16%2B20261215-aarch64-unknown-linux-gnu-install_only_stripped.tar.gz"
const pythonSHA = "377068f63325422b75679c9c1b3f9a73d5630ea545b289cfe4bc6b969dfd1c20"

func installPython(root, dir string, p Package) error {
	file, e := cached(root, pythonURL, pythonSHA)
	if e != nil {
		return e
	}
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
	tr := tar.NewReader(io.LimitReader(gz, 500<<20))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if h.Typeflag != tar.TypeReg || !(strings.HasPrefix(h.Name, "python/lib/") || h.Name == "python/bin/python3.12" || strings.Contains(h.Name, "LICENSE")) {
			continue
		}
		if strings.Contains(h.Name, "/site-packages/pip/") {
			continue
		}
		if e = writeBundleMember(dir, h.Name, tr, h.Size); e != nil {
			return e
		}
	}
	data, e := lockfiles.ReadFile("locks/" + p.Harness + ".json")
	if e != nil {
		return e
	}
	var wheels []dependency
	if e = json.Unmarshal(data, &wheels); e != nil {
		return e
	}
	// Only pinned binary wheels from PyPI. Never run setup.py or build scripts.
	paths := make([]string, len(wheels))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	var first sync.Once
	var failure error
	for idx, w := range wheels {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			if !strings.HasPrefix(w.URL, "https://files.pythonhosted.org/packages/") || !strings.HasSuffix(w.URL, ".whl") {
				first.Do(func() { failure = errors.New("无效 wheel 来源") })
				return
			}
			name, err := cached(root, w.URL, w.SHA256)
			if err != nil {
				first.Do(func() { failure = fmt.Errorf("%s: %w", w.Path, err) })
				return
			}
			paths[idx] = name
		}()
	}
	wg.Wait()
	if failure != nil {
		return failure
	}
	for _, filename := range paths {
		if e = installWheel(filepath.Join(dir, "site"), filename); e != nil {
			return e
		}
	}
	entry := map[string]string{"fast-agent": "from fast_agent.cli.commands.acp import main", "hermes": "from hermes_cli.main import main", "minion": "from minion_code.cli import run as main"}[p.Harness]
	if entry == "" {
		return errors.New("unknown Python entry point")
	}
	script := "import sys, importlib.metadata\nsys.argv[0]=" + fmt.Sprintf("%q", p.Command) + "\nif sys.argv[1:]==['--version']:\n    print(importlib.metadata.version(" + fmt.Sprintf("%q", p.RelativeFilePath) + "))\n    sys.exit(0)\n" + entry + "\nsys.exit(main())\n"
	return os.WriteFile(filepath.Join(dir, "program"), []byte(script), 0600)
}
func installWheel(dir, file string) error {
	z, e := zip.OpenReader(file)
	if e != nil {
		return e
	}
	defer z.Close()
	var total uint64
	for _, item := range z.File {
		if !item.Mode().IsRegular() {
			continue
		}
		name := item.Name
		if _, rel, found := strings.Cut(name, ".data/"); found {
			if !strings.HasPrefix(rel, "purelib/") && !strings.HasPrefix(rel, "platlib/") {
				continue
			}
			_, name, _ = strings.Cut(rel, "/")
		}
		if item.UncompressedSize64 > 512<<20 {
			return errors.New("wheel member too large")
		}
		total += item.UncompressedSize64
		if total > 1500<<20 {
			return errors.New("wheel too large")
		}
		src, e := item.Open()
		if e != nil {
			return e
		}
		e = writeBundleMember(dir, name, src, int64(item.UncompressedSize64))
		src.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
