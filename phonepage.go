package main

import (
	"errors"
	"fmt"
	"image"

	qrcode "github.com/skip2/go-qrcode"
)

// drawPhone 「手机编辑」页面：一个二维码；扫不了码就照着下面的地址和口令手动输入。
func (p *Painter) drawPhone(m *Model) []Hit {
	p.text("手机编辑 / Edit on your phone", M, 40, 42, true, 0)
	y := 132
	switch {
	case m.PhoneErr != "":
		p.text("手机编辑服务没有启动。", M, y+40, 40, false, 0)
		p.text("原因："+m.PhoneErr, M, y+112, 32, false, 90)
		p.text("多半是另一个看板还在运行。点「退出」后重新进入即可。", M, y+170, 32, false, 90)
	case m.PhoneAddr == "":
		p.text("Kindle 现在没有连上 Wi-Fi。", M, y+40, 40, false, 0)
		p.text("点「退出」回到书库，在设置里连上 Wi-Fi 后再进来。", M, y+112, 32, false, 90)
	default:
		url := "http://" + m.PhoneAddr + "/" + m.PhoneCode + "/"
		if err := p.drawQR(url, W/2, y, 470); err != nil {
			p.textCentered("二维码生成失败："+err.Error(), W/2, y+200, 30, false, 0)
		}
		y += 470 + 34
		p.textCentered("手机连上和 Kindle 相同的 Wi-Fi，扫码打开", W/2, y, 34, false, 0)
		y += 72
		p.textCentered("扫不了码，就在手机浏览器里输入这个地址和这一行口令", W/2, y, 28, false, 130)
		y += 52
		p.textCentered("http://"+m.PhoneAddr, W/2, y, 44, true, 0)
		y += 62
		p.textCentered(m.PhoneCode, W/2, y, 44, true, 0)
		y += 72
		p.textCentered("看板运行期间才能打开。手机上点保存后，这里立刻更新。", W/2, y, 28, false, 130)
	}

	fy := H - 96
	p.hline(M, W-M, fy-20, 200)
	p.button("返回 / Back", M, fy)
	p.button("退出 / Exit", W-M-170, fy)
	status := "地址和口令每次进来都一样，换手机也能用"
	if m.Notice != "" {
		status = m.Notice
	}
	p.textCentered(p.fit(status, W-2*M-380, 24, false), W/2, fy+3, 24, false, 95)
	p.textCentered("Designer WuZhen · www.alexzhenwu.com", W/2, fy+32, 20, false, 95)
	return []Hit{
		{image.Rect(M-8, fy-8, M+178, fy+68), "back", 0},
		{image.Rect(W-M-178, fy-8, W-M+8, fy+68), "exit", 0},
	}
}

// drawQR 以 (cx, top) 为顶边中点画一个二维码，整块（含留边）不超过 maxSide 见方。
// 四周留 4 个模块宽的空白，手机相机才认得出来。
func (p *Painter) drawQR(text string, cx, top, maxSide int) error {
	q, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return err
	}
	bm := q.Bitmap()
	// 库返回的位图可能自带空白边，先找出真正有墨迹的范围，按它来定每个模块多大
	bx0, by0, bx1, by1 := len(bm), len(bm), -1, -1
	for y, row := range bm {
		for x, v := range row {
			if v {
				if x < bx0 {
					bx0 = x
				}
				if x > bx1 {
					bx1 = x
				}
				if y < by0 {
					by0 = y
				}
				if y > by1 {
					by1 = y
				}
			}
		}
	}
	if bx1 < 0 {
		return errors.New("二维码是空的")
	}
	cols, rows := bx1-bx0+1, by1-by0+1
	const quiet = 4
	scale := maxSide / (max(cols, rows) + 2*quiet)
	if scale < 2 {
		return fmt.Errorf("二维码太密（%d 个模块）", max(cols, rows))
	}
	total := scale * (max(cols, rows) + 2*quiet)
	ox, oy := cx-total/2, top
	p.fillRect(ox, oy, ox+total, oy+total, 255)
	for y := by0; y <= by1; y++ {
		for x := bx0; x <= bx1 && x < len(bm[y]); x++ {
			if bm[y][x] {
				x0, y0 := ox+(quiet+x-bx0)*scale, oy+(quiet+y-by0)*scale
				p.fillRect(x0, y0, x0+scale, y0+scale, 0)
			}
		}
	}
	return nil
}
