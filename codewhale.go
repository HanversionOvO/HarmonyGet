package main

import (
	"encoding/binary"
	"errors"
	"os"
)

// The ARM64 musl fchmodat implementation tries fchmodat2 for nonzero
// flags. Report ENOSYS at that call site: musl then applies its normal
// AT_SYMLINK_NOFOLLOW handling and propagates actual permission errors.
func adaptCodeWhale(file string) error {
	const before = "3b65f6dd57e415ce2b5afffde5e9deecbe5954f81fc99465d4b4992241717844"
	const after = "8045dc30b70d70443443307545b568891a13cba8f184abf74a9de12f892292ae"
	const offset = 0x655ae0c - 0x400000
	if sum, e := digest(file); e != nil || sum != before {
		return errors.New("CodeWhale 上游校验失败")
	}
	f, e := os.OpenFile(file, os.O_RDWR, 0)
	if e != nil {
		return e
	}
	var buf [12]byte
	if _, e = f.ReadAt(buf[:], offset-4); e == nil {
		if binary.LittleEndian.Uint32(buf[:]) != 0xd2803888 || binary.LittleEndian.Uint32(buf[4:]) != 0xd4000001 || binary.LittleEndian.Uint32(buf[8:]) != 0x3100981f {
			e = errors.New("CodeWhale 系统调用位置不匹配")
		} else {
			binary.LittleEndian.PutUint32(buf[4:], 0x928004a0)
			_, e = f.WriteAt(buf[4:8], offset)
		}
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if sum, e := digest(file); e != nil || sum != after {
		return errors.New("CodeWhale 适配文件校验失败")
	}
	return nil
}
