package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func shellenv(root, shell, path string) (string, error) {
	if shell == "" {
		shell = filepath.Base(os.Getenv("SHELL"))
		if shell != "fish" {
			shell = "sh"
		}
	}
	if strings.ContainsAny(root, ":\n\r") {
		return "", errors.New("安装路径中不能包含冒号或换行")
	}
	bin := filepath.Join(root, "bin")
	// In fish, a single-quoted string recognizes backslash and apostrophe.
	if shell == "fish" {
		q := strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(root)
		return fmt.Sprintf("set -gx HARMONYGET_HOME '%s'\nset -gx HARMONYGET_PREFIX \"$HARMONYGET_HOME\"\nfish_add_path --global --move --path \"$HARMONYGET_HOME/bin\"\n", q), nil
	}
	if shell != "sh" && shell != "bash" && shell != "zsh" && shell != "ksh" {
		return "", errors.New("支持 sh、bash、zsh、ksh 和 fish")
	}
	// Keep the order of other tools. Shell-quote all input, including PATH
	// entries that contain spaces, single quotes or command substitution.
	paths := []string{bin}
	for _, part := range filepath.SplitList(path) {
		if part != bin {
			paths = append(paths, part)
		}
	}

	return fmt.Sprintf("export HARMONYGET_HOME=%s\nexport HARMONYGET_PREFIX=\"$HARMONYGET_HOME\"\nexport PATH=%s\n",
		shellQuote(root), shellQuote(strings.Join(paths, ":"))), nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
