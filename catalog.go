package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed catalog.json
var embedded []byte

const catalogURL = "https://github.com/HanversionOvO/HarmonyGet/releases/latest/download/catalog.json"

type Package struct {
	PackageIdentifier, PackageVersion                                    string
	PackageRevision                                                      int
	PackageName, Publisher, PackageUrl, License, Command, Harness, Notes string
	Architecture, InstallerType, NestedInstallerType                     string
	InstallerUrl, InstallerSha256, RelativeFilePath, Runtime             string
}
type catalog struct {
	SchemaVersion int
	Packages      []Package
}
type policy struct{ command, harness, runtime, member, urlPattern string }

// A source may pin a newer release, never supply a shell program, a new
// command alias or a URL outside the vendor's distribution channel.
var policies = map[string]policy{
	"OpenAI.Codex": {"codex", "codex", "static", "codex-aarch64-unknown-linux-musl",
		`^https://github\.com/openai/codex/releases/download/rust-v@VERSION/codex-aarch64-unknown-linux-musl\.tar\.gz$`},
	"Anthropic.ClaudeCode": {"claude", "claude-code", "hg-glibc", "package/claude",
		`^https://registry\.npmjs\.org/@anthropic-ai/claude-code-linux-arm64/-/claude-code-linux-arm64-@VERSION\.tgz$`},
	"Google.AntigravityCLI": {"agy", "antigravity", "hg-glibc", "antigravity",
		`^https://storage\.googleapis\.com/antigravity-public/antigravity-cli/@VERSION-[0-9]+/linux-arm/cli_linux_arm64\.tar\.gz$`},
}

var versionRE = regexp.MustCompile(`^[0-9]{1,8}\.[0-9]{1,8}\.[0-9]{1,8}$`)
var hashRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (p Package) validate() error {
	if p.portable() {
		return p.validatePortable()
	}
	allowed, ok := policies[p.PackageIdentifier]
	// Keep legacy standalone receipts readable for upgrades and removals.
	if p.PackageIdentifier == "OpenAI.Codex" && p.PackageRevision >= 3 {
		allowed.member = "bin/codex"
		allowed.urlPattern = strings.Replace(allowed.urlPattern, "/codex-aarch64-", "/codex-package-aarch64-", 1)
	}
	if !ok || p.Command != allowed.command || p.Harness != allowed.harness || p.Runtime != allowed.runtime || p.RelativeFilePath != allowed.member ||
		p.Architecture != "arm64" || p.InstallerType != "tar.gz" || p.NestedInstallerType != "portable" ||
		p.PackageRevision < 1 || !versionRE.MatchString(p.PackageVersion) || !hashRE.MatchString(p.InstallerSha256) {
		return errors.New("不支持的包清单或安装方式")
	}
	pattern := strings.Replace(allowed.urlPattern, "@VERSION", regexp.QuoteMeta(p.PackageVersion), 1)
	if !regexp.MustCompile(pattern).MatchString(p.InstallerUrl) {
		return errors.New("安装地址不在上游允许范围内")
	}
	for _, s := range []string{p.PackageName, p.PackageUrl, p.Publisher, p.License, p.Notes} {
		if s == "" || strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
			return errors.New("清单信息不完整")
		}
	}
	return nil
}

func (p Package) tag() string {
	if !p.available() {
		return "-"
	}
	return fmt.Sprintf("%s-r%d", p.PackageVersion, p.PackageRevision)
}
func (p Package) newer(other Package) bool {
	a, b := strings.Split(p.PackageVersion, "."), strings.Split(other.PackageVersion, ".")
	for i := range a {
		l, _ := strconv.Atoi(a[i])
		r, _ := strconv.Atoi(b[i])
		if l != r {
			return l > r
		}
	}
	return p.PackageRevision > other.PackageRevision
}
func (p Package) exact(key string) bool {
	for _, v := range []string{p.PackageIdentifier, p.Command, p.Harness, p.PackageName} {
		if strings.EqualFold(key, v) {
			return true
		}
	}
	return false
}
func (p Package) matches(key string) bool {
	return strings.Contains(strings.ToLower(strings.Join([]string{p.PackageIdentifier, p.Command, p.Harness, p.PackageName}, " ")), strings.ToLower(key))
}
func decode(b []byte) (catalog, error) {
	var cat catalog
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&cat); err != nil {
		return cat, err
	}
	if d.Decode(new(any)) != io.EOF || cat.SchemaVersion != 1 || len(cat.Packages) == 0 {
		return cat, errors.New("源格式不支持")
	}
	seen := map[string]bool{}
	for _, p := range cat.Packages {
		if err := p.validate(); err != nil {
			return cat, fmt.Errorf("%q: %w", p.PackageIdentifier, err)
		}
		key := p.PackageIdentifier + "/" + p.PackageVersion
		if seen[key] {
			return cat, errors.New("包版本重复")
		}
		seen[key] = true
	}
	sort.Slice(cat.Packages, func(i, j int) bool {
		a, b := cat.Packages[i], cat.Packages[j]
		if a.PackageIdentifier == b.PackageIdentifier {
			return a.newer(b)
		}
		return a.PackageIdentifier < b.PackageIdentifier
	})
	return cat, nil
}
func (c catalog) selectPackage(key, version string) (Package, error) {
	for _, p := range c.Packages {
		if p.exact(key) && (version == "" || version == p.PackageVersion) {
			return p, nil
		}
	}
	return Package{}, fmt.Errorf("未找到匹配的包或版本 %q，请先使用 search", key)
}
func (c catalog) newest() []Package {
	out := []Package{}
	for _, p := range c.Packages {
		if len(out) == 0 || out[len(out)-1].PackageIdentifier != p.PackageIdentifier {
			out = append(out, p)
		}
	}
	return out
}

var client = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) > 7 {
		return errors.New("不安全的下载重定向")
	}
	return nil
}}

func download(address string, out io.Writer, limit int64) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return errors.New("需要 HTTPS 下载地址")
	}
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "HarmonyGet/"+version)
	req.Header.Set("Accept-Encoding", "identity")
	r, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 %s: %w", u.Hostname(), err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("%s 请求失败 HTTP %d", u.Hostname(), r.StatusCode)
	}
	if r.ContentLength > limit {
		return errors.New("下载文件过大")
	}
	n, err := io.Copy(out, io.LimitReader(r.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit || n == 0 {
		return errors.New("下载文件大小异常")
	}
	return nil
}
func source(root string, update bool) (catalog, error) {
	path := filepath.Join(root, "catalog.json")
	if !update {
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			b = embedded
		} else if err != nil {
			return catalog{}, err
		}
		cached, err := decode(b)
		if err != nil {
			return cached, err
		}
		// A cached pre-upgrade catalog may only list three CLI packages.
		// Merge missing entries and prefer the latest vetted revision.
		for _, p := range reviewed {
			found := false
			for i, old := range cached.Packages {
				if old.PackageIdentifier == p.PackageIdentifier && old.PackageVersion == p.PackageVersion {
					found = true
					if p.available() && p.newer(old) {
						cached.Packages[i] = p
					}
					break
				}
			}
			if !found {
				cached.Packages = append(cached.Packages, p)
			}
		}
		sort.Slice(cached.Packages, func(i, j int) bool {
			a, b := cached.Packages[i], cached.Packages[j]
			if a.PackageIdentifier == b.PackageIdentifier {
				return a.newer(b)
			}
			return a.PackageIdentifier < b.PackageIdentifier
		})
		return cached, nil
	}
	var b bytes.Buffer
	if err := download(catalogURL, &b, 4<<20); err != nil {
		return catalog{}, err
	}
	c, err := decode(b.Bytes())
	if err != nil {
		return c, err
	}
	return c, atomicFile(path, b.Bytes(), 0600)
}
