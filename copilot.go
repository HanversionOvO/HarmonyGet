package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// The vendor CLI unpacks its runtime on first use. Prepare this in a
// dedicated directory, outside any existing account or user cache.
func prepareCopilot(dir string) error {
	home, err := os.MkdirTemp(dir, ".first-start-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "run"), "--version")
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "LANG=en_US.UTF-8", "TMPDIR=" + home}
	cmd.Dir = home
	// The first invocation cannot load its native bindings until signed.
	_ = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for name, sum := range map[string]string{
		"prebuilds/linux-arm64/cli-native.node":                                                "a7aa5225100aad52728d649d4b7ab5ee2d70adb7bb896257fc5964318906f0e5",
		"prebuilds/linux-arm64/runtime.node":                                                   "c26bb3a6d4d49afbfc7c0bca57cfc9850897cf7b82c923d4cf962efcc776152a",
		"webview/node_modules/@webviewjs/webview-linux-arm64-gnu/webview.linux-arm64-gnu.node": "32a27a54380dea3ed9c0d05f3c377af29e374da333b5612d25aa1323f33cc222",
	} {
		file := filepath.Join(dir, "cache/copilot/pkg/linux-arm64/1.0.129", name)
		if got, err := digest(file); err != nil || got != sum {
			return errors.New("Copilot 原生组件校验失败 " + name)
		}
		if err := sign(file); err != nil {
			return err
		}
	}
	return nil
}
