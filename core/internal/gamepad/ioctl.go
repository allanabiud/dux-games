package gamepad

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	eviocgabs   = 0x80184540
	eviocsmask  = 0x40104593
	keyMaskSize = 0x300 / 8
)

type absInfo struct{ value, low, high, fuzz, flat, resolution int32 }

type inputMask struct {
	kind  uint32
	size  uint32
	codes uint64
}

// prepare reads the range of each axis, and asks the kernel to wake us only for what is used. The right stick
// would otherwise keep reporting every tremble.
func prepare(file *os.File) map[uint16]axis {
	axes := map[uint16]axis{
		absX: {-32768, 32767, 0}, absY: {-32768, 32767, 0},
		absHatX: {-1, 1, 0}, absHatY: {-1, 1, 0},
	}
	conn, err := file.SyscallConn()
	if err != nil {
		return axes
	}
	_ = conn.Control(func(fd uintptr) {
		for _, code := range []uint16{absX, absY, absHatX, absHatY, absZ, absRX, absRZ, absGas, absBrake} {
			var info absInfo
			if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, eviocgabs+uintptr(code), uintptr(unsafe.Pointer(&info))); errno == 0 {
				axes[code] = axis{info.low, info.high, info.value}
			}
		}
		used := []uint16{absX, absY, absHatX, absHatY}
		for _, t := range triggersOf(axes) {
			if t.axis != 0 {
				used = append(used, t.axis)
			}
		}
		setMask(fd, evAbs, used, axisCount/8)
		setMask(fd, evKey, []uint16{btnSouth, btnEast, btnNorth, btnWest, btnTL, btnTR, btnTL2, btnTR2, btnSelect, btnStart, btnThumbR, btnUp, btnDown, btnLeft, btnRight}, keyMaskSize)
	})
	return axes
}

func setMask(fd uintptr, kind uint32, codes []uint16, size int) {
	bits := make([]byte, size)
	for _, code := range codes {
		bits[code/8] |= 1 << (code % 8)
	}
	var pinned runtime.Pinner
	pinned.Pin(&bits[0])
	defer pinned.Unpin()
	mask := inputMask{kind: kind, size: uint32(size), codes: uint64(uintptr(unsafe.Pointer(&bits[0])))}
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, fd, eviocsmask, uintptr(unsafe.Pointer(&mask)))
}
