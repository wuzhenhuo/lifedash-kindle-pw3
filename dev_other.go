//go:build !linux

package main

import "errors"

// 这些功能只在 Kindle（Linux）上有意义；在电脑上只用于生成预览图和图标。

func fbinkPath() string              { return "" }
func readBattery() (int, bool)       { return 87, false }
func keepAwake()                     {}
func openTouch() (<-chan Tap, error) { return nil, errors.New("touch input only works on the Kindle") }
