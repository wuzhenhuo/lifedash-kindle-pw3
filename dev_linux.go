//go:build linux

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// fbinkPath 越狱自带的 FBInk；找不到就退回系统自带的 eips。
// 启动脚本会把 fbink 拷到 /var/tmp 并通过 LIFEDASH_FBINK 告知路径。
func fbinkPath() string {
	candidates := []string{os.Getenv("LIFEDASH_FBINK"), "/var/tmp/fbink", "/mnt/us/libkh/bin/fbink", "/mnt/us/koreader/fbink", "/usr/bin/fbink"}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// readBattery 读取 Paperwhite 3 的电量与充电状态。
func readBattery() (int, bool) {
	b, err := os.ReadFile("/sys/devices/system/wario_battery/wario_battery0/battery_capacity")
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0, false
	}
	charging := false
	if c, err := os.ReadFile("/sys/devices/system/wario_charger/wario_charger0/charging"); err == nil {
		charging = strings.TrimSpace(string(c)) == "1"
	}
	return n, charging
}

// keepAwake 告诉电源管理：别锁屏、别休眠。
func keepAwake() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exec.CommandContext(ctx, "lipc-set-prop", "com.lab126.powerd", "preventScreenSaver", "1").Run()
}

// absRange 读取绝对轴的范围（EVIOCGABS）。
// struct input_absinfo 的布局依次是 value、minimum、maximum、fuzz、flat、resolution，各 4 字节。
func absRange(fd, code int) (min, max int32, ok bool) {
	var buf [24]byte
	req := uintptr(0x80000000 | uint32(24)<<16 | uint32('E')<<8 | uint32(0x40+code))
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return 0, 0, false
	}
	min = int32(binary.LittleEndian.Uint32(buf[4:8]))
	max = int32(binary.LittleEndian.Uint32(buf[8:12]))
	return min, max, max > min
}

// openTouch 找到带多点触控坐标轴的输入设备并开始读事件。
func openTouch() (<-chan Tap, error) {
	devices, _ := filepath.Glob("/dev/input/event*")
	for _, dev := range devices {
		fd, err := syscall.Open(dev, syscall.O_RDONLY, 0)
		if err != nil {
			continue
		}
		xmin, xmax, okX := absRange(fd, 53) // ABS_MT_POSITION_X
		ymin, ymax, okY := absRange(fd, 54) // ABS_MT_POSITION_Y
		if !okX || !okY {
			syscall.Close(fd)
			continue
		}
		log.Printf("touch device %s: x %d..%d y %d..%d", dev, xmin, xmax, ymin, ymax)
		ch := make(chan Tap, 8)
		go touchLoop(fd, int(xmin), int(xmax), int(ymin), int(ymax), ch)
		return ch, nil
	}
	return nil, errors.New("no touch device found")
}

// touchLoop 读取 evdev 事件，手指抬起时上报一次点击。
func touchLoop(fd, xmin, xmax, ymin, ymax int, ch chan<- Tap) {
	defer syscall.Close(fd)
	defer close(ch)
	var buf [16 * 64]byte
	x, y, sx, sy := -1, -1, -1, -1
	active, seenPos, sent := false, false, false
	dx, dy := xmax-xmin, ymax-ymin
	for {
		n, err := syscall.Read(fd, buf[:])
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return
		}
		for off := 0; off+16 <= n; off += 16 {
			typ := binary.LittleEndian.Uint16(buf[off+8:])
			code := binary.LittleEndian.Uint16(buf[off+10:])
			val := int32(binary.LittleEndian.Uint32(buf[off+12:]))
			switch {
			case typ == 3 && code == 53:
				x, seenPos = int(val), true
			case typ == 3 && code == 54:
				y, seenPos = int(val), true
			case typ == 3 && code == 57: // ABS_MT_TRACKING_ID，-1 表示手指离开
				active = val >= 0
			case typ == 1 && code == 330: // BTN_TOUCH
				active = val == 1
			case typ == 0 && code == 0: // SYN_REPORT
				switch {
				case active && seenPos && !sent:
					sx = (x - xmin) * (W - 1) / dx
					sy = (y - ymin) * (H - 1) / dy
					sent = true
				case !active && sent:
					ch <- Tap{sx, sy}
					sent, seenPos = false, false
				case !active:
					seenPos = false
				}
			}
		}
	}
}
