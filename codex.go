package main

import (
	"encoding/binary"
	"errors"
	"os"
)

// HarmonyOS terminates a caller of close_range instead of returning ENOSYS.
// Codex already handles a nonzero return by walking /proc/self/fd and
// applying FD_CLOEXEC individually, respecting the original keep list.
// Select that branch at both call sites in close_inherited_fds_except:
// https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/utils/pty/src/linux_fds.rs
// Other code, including the Linux sandbox, stays unchanged.
func adaptCodex(file string) error {
	const before = "d18547f82cd1c96d6610efd397cf313a64da3803bc2ee037fe20002ff65d624e"
	const after = "6c760b6aa0e263756fe947f4777a61d914b34d8d9e2515c4a068554d1f2c6b68"
	if sum, err := digest(file); err != nil || sum != before {
		return errors.New("Codex 可执行文件与当前鸿蒙适配版本不匹配")
	}
	f, err := os.OpenFile(file, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := adaptCodexCalls(f); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if sum, err := digest(file); err != nil || sum != after {
		return errors.New("Codex 适配文件校验失败")
	}
	return nil
}

func adaptCodexCalls(f *os.File) error {
	const textBase = 0x400000
	const returnFailure = 0x92800000 // mov x0, #-1 (never report a successful close)
	const unavailable = 0x928004a0   // mov x0, #-ENOSYS
	var buf [4]byte
	for _, site := range []struct {
		pc                       int64
		instruction, replacement uint32
	}{
		{0xcef9ec8, 0x9470f655, returnFailure}, // gaps between explicitly inherited descriptors
		{0xcef9ee4, 0x9470f64e, returnFailure}, // fast path when no descriptors are inherited
		// The tui-logs thread tries openat2. The HarmonyOS terminal sends
		// SIGSYS instead of returning ENOSYS. Report it as unsupported,
		// leaving the caller's own fallback and error handling intact.
		{0xc73040, 0xd4000001, unavailable},
	} {
		offset := site.pc - textBase
		if _, err := f.ReadAt(buf[:], offset); err != nil {
			return err
		}
		if binary.LittleEndian.Uint32(buf[:]) != site.instruction {
			return errors.New("无法确认 Codex 系统调用")
		}
		binary.LittleEndian.PutUint32(buf[:], site.replacement)
		if _, err := f.WriteAt(buf[:], offset); err != nil {
			return err
		}
	}
	return nil
}
