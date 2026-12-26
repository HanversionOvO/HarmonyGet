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
	const after = "e5edfbf2c12ad37d098e65534b309196fb4776dfbd3eea711cb47858cbb6071f"
	if sum, err := digest(file); err != nil || sum != before {
		return errors.New("Codex 可执行文件与当前鸿蒙适配版本不匹配")
	}
	f, err := os.OpenFile(file, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := adaptCodexFds(f); err != nil {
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

func adaptCodexFds(f *os.File) error {
	const textBase = 0x400000
	const returnFailure = 0x92800000 // mov x0, #-1 (never report a successful close)
	var buf [4]byte
	for _, site := range []struct {
		pc          int64
		instruction uint32
	}{
		{0xcef9ec8, 0x9470f655}, // gaps between explicitly inherited descriptors
		{0xcef9ee4, 0x9470f64e}, // fast path when no descriptors are inherited
	} {
		offset := site.pc - textBase
		if _, err := f.ReadAt(buf[:], offset); err != nil {
			return err
		}
		if binary.LittleEndian.Uint32(buf[:]) != site.instruction {
			return errors.New("无法确认 Codex 文件描述符清理调用")
		}
		binary.LittleEndian.PutUint32(buf[:], returnFailure)
		if _, err := f.WriteAt(buf[:], offset); err != nil {
			return err
		}
	}
	return nil
}
