package main

import (
	_ "embed"
	"errors"
	"os"
)

// The ARM64 Linux CLI probes CLONE_NEWUSER while computing available modes.
// HarmonyOS terminates the process on that request. The local ABI adapter
// rejects it with EPERM, so no user namespace is created. All permission and
// tool approval decisions remain with the CLI and its client.
//
//go:embed runtime/agy/deny-userns.bin
var denyUserNamespace []byte

func adaptAgy(file string) error {
	const before = "b7af02535434b311c945e491d821934880ccb498b888685854239e801c0f9650"
	const after = "ea266fb3c64838bb7740258e5d87e651702c94675fef2baa5ceba14caaffc614"
	if sum, e := digest(file); e != nil || sum != before || len(denyUserNamespace) != 80 {
		return errors.New("AGY 版本与鸿蒙兼容层不匹配，保留原安装")
	}
	f, err := os.OpenFile(file, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteAt(denyUserNamespace, 0xa21c6d0)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if sum, e := digest(file); e != nil || sum != after {
		return errors.New("AGY 适配结果校验失败")
	}
	return nil
}
