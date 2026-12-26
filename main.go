package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
)

const version = "0.1.4"
const usage = `HarmonyGet 0.1.4  ·  HarmonyOS PC arm64

  harmonyget shellenv [sh|bash|zsh|fish]   输出当前 Shell 的环境设置
  harmonyget search [关键词]                 查找软件包
  harmonyget show <名称>                    查看来源、版本和适配说明
  harmonyget install <名称> [--version X.Y.Z] [--force]
  harmonyget list                          列出托管的软件包
  harmonyget upgrade [名称 | --all]          不加参数时列出可用升级
  harmonyget verify <名称 | --all>           检查已安装文件
  harmonyget uninstall <名称>               只删除 HarmonyGet 管理的版本
  harmonyget source list | source update    查看或更新官方清单

可使用包 ID、命令名或 MKAgent Harness ID。支持 --id、--exact、--json。
例如 harmonyget install --id OpenAI.Codex -e
安装目录默认为 ~/.harmonyget，可用 HARMONYGET_HOME 指定绝对路径。`

type options struct {
	action, key, version    string
	json, all, force, exact bool
}

func parse(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return o, nil
	}
	o.action = args[0]
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--json":
			o.json = true
		case "-e", "--exact":
			o.exact = true
		case "--force":
			o.force = true
		case "--all":
			o.all = true
		case "--version", "-v", "--id":
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
				return o, errors.New("参数不完整 " + a)
			}
			if a == "--id" {
				if o.key != "" {
					return o, errors.New("请只指定一个包")
				}
				o.key = args[i]
				o.exact = true
			} else {
				o.version = args[i]
			}
		default:
			if strings.HasPrefix(a, "-") || o.key != "" {
				return o, errors.New("无法识别参数 " + a)
			}
			o.key = a
		}
	}
	if o.all && (o.key != "" || (o.action != "upgrade" && o.action != "verify")) {
		return o, errors.New("--all 仅支持 upgrade 和 verify，且不接受包名")
	}
	if o.force && o.action != "install" {
		return o, errors.New("--force 仅支持 install")
	}
	if o.version != "" && (o.action != "install" && o.action != "show") {
		return o, errors.New("此命令不支持指定版本")
	}
	return o, nil
}

type row struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Command string `json:"command"`
	Harness string `json:"harness"`
	Status  string `json:"status"`
	Note    string `json:"note,omitempty"`
}

func result(p Package, state string) row {
	if !p.available() {
		state = "unavailable"
	}
	r := row{p.PackageIdentifier, p.tag(), p.Command, p.Harness, state, ""}
	if !p.available() {
		r.Note = p.Notes
	}
	return r
}
func display(rows []row, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(os.Stdout).Encode(rows)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
	fmt.Fprintln(w, "ID\tVERSION\tCOMMAND\tHARNESS\tSTATUS")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Version, r.Command, r.Harness, r.Status)
	}
	return w.Flush()
}
func run(o options) error {
	switch o.action {
	case "", "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "version", "--version", "-v":
		fmt.Println(version)
		return nil
	case "shellenv", "source", "search", "show", "list", "install", "upgrade", "verify", "uninstall":
	default:
		return errors.New("未知命令，请使用 harmonyget --help")
	}
	root := os.Getenv("HARMONYGET_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = filepath.Join(home, ".harmonyget")
	}
	root = filepath.Clean(root)
	if !filepath.IsAbs(root) || root == "/" {
		return errors.New("需要独立的绝对安装路径")
	}
	if o.action == "shellenv" {
		if o.json {
			return errors.New("shellenv 只输出 Shell 代码")
		}
		s, err := shellenv(root, o.key, os.Getenv("PATH"))
		if err == nil {
			fmt.Print(s)
		}
		return err
	}
	update := o.action == "source" && o.key == "update"
	if update || o.action == "install" || o.action == "uninstall" || o.action == "upgrade" {
		unlock, err := lock(root)
		if err != nil {
			return err
		}
		defer unlock()
	}
	c, err := source(root, update)
	if err != nil {
		return err
	}
	if o.action == "source" {
		if o.key != "list" && !update {
			return errors.New("请使用 source list 或 source update")
		}
		if o.json {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"name": "HarmonyGet", "url": catalogURL, "packages": len(c.newest())})
		}
		fmt.Printf("HarmonyGet  %d packages  %s\n", len(c.newest()), catalogURL)
		return nil
	}
	rows := []row{}
	if o.action == "search" {
		for _, p := range c.newest() {
			if (o.exact && p.exact(o.key)) || (!o.exact && p.matches(o.key)) {
				rows = append(rows, result(p, "available"))
			}
		}
		return display(rows, o.json)
	}
	if o.action == "list" || o.all || (o.action == "upgrade" && o.key == "") {
		for _, p := range c.newest() {
			if !p.available() || o.key != "" && !p.matches(o.key) {
				continue
			}
			dir, r, e := installed(root, p)
			if e != nil {
				return e
			}
			if dir == "" {
				continue
			}
			state := "installed"
			if o.action == "upgrade" && !p.newer(r.Package) {
				continue
			}
			if o.all {
				state, e = manage(root, o.action, p, false)
				if e != nil {
					return e
				}
				if o.action == "upgrade" {
					r.Package = p
				}
			} else if p.newer(r.Package) {
				state = "upgrade -> " + p.tag()
			}
			rows = append(rows, result(r.Package, state))
		}
		return display(rows, o.json)
	}
	if o.key == "" {
		return errors.New("请指定一个包，例如 codex")
	}
	p, err := c.selectPackage(o.key, o.version)
	if err != nil {
		return err
	}
	if o.action == "show" {
		if o.json {
			return json.NewEncoder(os.Stdout).Encode(p)
		}
		fmt.Printf("%s  %s  %s\n%s\n%s\n%s\nSHA-256  %s\n%s\n", p.PackageName, p.PackageIdentifier, p.tag(), p.License, p.PackageUrl, p.InstallerUrl, p.InstallerSha256, p.Notes)
		return nil
	}
	if o.action == "verify" || o.action == "uninstall" || o.action == "upgrade" {
		dir, r, e := installed(root, p)
		if e != nil {
			return e
		}
		if dir != "" && (o.action != "upgrade" || !p.newer(r.Package)) {
			p = r.Package
		}
	}
	if !o.json && (o.action == "install" || o.action == "upgrade") {
		fmt.Fprintln(os.Stderr, p.PackageIdentifier, p.tag(), p.Notes)
	}
	state, err := manage(root, o.action, p, o.force)
	if err != nil {
		return err
	}
	return display([]row{result(p, state)}, o.json)
}
func main() {
	opts, err := parse(os.Args[1:])
	if err == nil {
		err = run(opts)
	}
	if err != nil {
		if opts.json {
			json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
		} else {
			fmt.Fprintln(os.Stderr, "HarmonyGet:", err)
		}
		os.Exit(1)
	}
}
