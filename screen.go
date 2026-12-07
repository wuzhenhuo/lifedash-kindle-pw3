package main

import (
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"time"
)

// Tap 一次点击，已换算成屏幕坐标 (0..W-1, 0..H-1)。
type Tap struct {
	X, Y int
}

// showScreen 把画好的图交给 fbink（没有则退回 eips）显示到墨水屏上。
// flash 为 true 时做一次整屏黑白反转刷新，用来清残影。
func showScreen(fbink string, img *image.Gray, flash bool) error {
	f, err := os.CreateTemp("", "lifedash-*.png")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	var cmd *exec.Cmd
	if fbink != "" {
		args := []string{}
		if flash {
			args = append(args, "-f")
		}
		args = append(args, "-g", "file="+name)
		cmd = exec.Command(fbink, args...)
	} else {
		args := []string{}
		if flash {
			args = append(args, "-f")
		}
		args = append(args, "-g", name)
		cmd = exec.Command("eips", args...)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(25 * time.Second):
		cmd.Process.Kill()
		return errors.New("display timed out")
	}
}
