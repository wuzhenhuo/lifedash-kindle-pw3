package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token.txt")

	// 第一次：生成并保存
	tok := loadToken(path)
	if !validToken(tok) {
		t.Fatalf("生成的口令不合法: %q", tok)
	}
	saved, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(saved)) != tok {
		t.Fatalf("口令没有保存到文件: %q %v", saved, err)
	}

	// 第二次：读回同一个
	if again := loadToken(path); again != tok {
		t.Errorf("第二次读到的口令变了: %q -> %q", tok, again)
	}

	// 文件里是坏内容：重新生成
	if err := os.WriteFile(path, []byte("not a token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if bad := loadToken(path); !validToken(bad) {
		t.Errorf("坏文件没有重新生成口令: %q", bad)
	}

	// 两次生成的口令互不相同
	if a, b := newToken(), newToken(); a == b {
		t.Errorf("两次生成的口令相同: %q", a)
	}
}

func TestSanitize(t *testing.T) {
	long := strings.Repeat("长", 260)
	var req phoneSaveRequest
	if err := json.Unmarshal([]byte(`{"todos":[{"text":"  第一条  ","done":false},{"text":"   ","done":true},{"text":"`+long+`","done":true}]}`), &req); err != nil {
		t.Fatal(err)
	}
	got := sanitize(req)
	if len(got) != 2 {
		t.Fatalf("应保留 2 条，得到 %d 条: %v", len(got), got)
	}
	if got[0].Text != "第一条" || got[0].Done {
		t.Errorf("第一条不对: %+v", got[0])
	}
	if r := []rune(got[1].Text); len(r) != 201 || !got[1].Done {
		t.Errorf("过长的一条没有截到 200 字加省略号: %d 个字符", len(r))
	}
}

func TestPhoneHandlers(t *testing.T) {
	var current []Todo
	h := &phoneHub{
		token: "ABCDEFGH23",
		get:   func() []Todo { return append([]Todo(nil), current...) },
		set: func(ts []Todo) error {
			current = ts
			return nil
		},
	}
	srv := httptest.NewServer(h.handler())
	defer srv.Close()
	base := srv.URL + "/ABCDEFGH23/"

	// 网页
	resp, err := http.Get(base)
	if err != nil {
		t.Fatal(err)
	}
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "待办") || !strings.Contains(body, "fetch('list')") {
		t.Errorf("编辑页不对: HTTP %d, 长度 %d", resp.StatusCode, len(body))
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type 不对: %q", ct)
	}

	// 读取
	current = []Todo{{Text: "第一条待办", Done: false}, {Text: "第二条待办", Done: true}}
	resp, err = http.Get(base + "list")
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Todos []Todo `json:"todos"`
	}
	if err := json.Unmarshal([]byte(readBody(t, resp)), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Todos) != 2 || listed.Todos[0].Text != "第一条待办" || !listed.Todos[1].Done {
		t.Errorf("读取结果不对: %+v", listed.Todos)
	}

	// 保存
	resp, err = http.Post(base+"save", "application/json", strings.NewReader(`{"todos":[{"text":"手机上改过的待办","done":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("保存失败: HTTP %d %s", resp.StatusCode, readBody(t, resp))
	}
	resp.Body.Close()
	if len(current) != 1 || current[0].Text != "手机上改过的待办" {
		t.Errorf("保存后数据不对: %+v", current)
	}

	// 坏请求
	resp, err = http.Post(base+"save", "application/json", strings.NewReader(`{not json`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("坏 JSON 应返回 400，得到 %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp, err = http.Get(base + "save")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET save 应返回 405，得到 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 口令不对一律 404，不泄露任何东西
	for _, path := range []string{"/", "/wrongtoken/", "/ABCDEFGH23x/", "/ABCDEFGH23/list/"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s 应返回 404，得到 %d", path, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// newTestPainter 用项目自带的两份字体建画笔；字体不在时跳过对应的测试。
func newTestPainter(t *testing.T) *Painter {
	t.Helper()
	p, err := NewPainter(filepath.Join("fonts", "SourceHanSansCN-Regular.otf"), filepath.Join("fonts", "SourceHanSansCN-Bold.otf"))
	if err != nil {
		t.Skipf("没有字体文件，跳过: %v", err)
	}
	return p
}

func inkBounds(img *image.Gray, region image.Rectangle) (minX, maxX, minY, maxY int, any bool) {
	minX, minY, maxX, maxY = region.Max.X, region.Max.Y, -1, -1
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if img.GrayAt(x, y).Y < 128 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
				any = true
			}
		}
	}
	return
}

func TestDrawQR(t *testing.T) {
	p := newTestPainter(t)
	p.clear()
	url := "http://192.168.1.20:8787/TESTCODE1/"
	if err := p.drawQR(url, W/2, 100, 470); err != nil {
		t.Fatal(err)
	}
	minX, maxX, minY, maxY, any := inkBounds(p.img, image.Rect(0, 90, W, 600))
	if !any {
		t.Fatal("没有画出任何东西")
	}
	sideX, sideY := maxX-minX+1, maxY-minY+1
	// 整块上限 470，两侧各留 4 个模块，所以二维码本身应占大约 350 像素
	if sideX != sideY || sideX > 470 || sideX < 330 {
		t.Fatalf("二维码不是预期的大小: %d x %d", sideX, sideY)
	}
	if minX < 0 || maxX >= W {
		t.Fatalf("二维码超出屏幕: x %d..%d", minX, maxX)
	}

	// 从左上角定位图案的顶边量出单个模块的宽度（顶边正好是 7 个模块）
	run := 0
	for x := minX; x <= maxX && p.img.GrayAt(x, minY+1).Y < 128; x++ {
		run++
	}
	if run%7 != 0 || run/7 < 4 {
		t.Fatalf("定位图案顶边宽度不对: %d 像素", run)
	}
	s := run / 7
	module := func(cx, cy int) bool { // 模块坐标 (cx, cy) 的中心是否是黑的
		return p.img.GrayAt(minX+cx*s+s/2, minY+cy*s+s/2).Y < 128
	}
	// 左上定位图案：7×7 的黑框，中间一圈白，中心 3×3 黑
	for _, c := range [][2]int{{0, 0}, {3, 0}, {6, 0}, {0, 3}, {6, 3}, {0, 6}, {3, 6}, {6, 6}, {3, 3}, {2, 2}, {4, 4}} {
		if !module(c[0], c[1]) {
			t.Errorf("左上定位图案的模块 %v 应为黑", c)
		}
	}
	for _, c := range [][2]int{{1, 3}, {3, 1}, {5, 3}, {3, 5}, {1, 1}} {
		if module(c[0], c[1]) {
			t.Errorf("左上定位图案的模块 %v 应为白", c)
		}
	}
	// 右上和左下的定位图案左上角模块是黑的（二维码是方的，它们紧贴另外两个角）
	n := sideX / s
	if n*s != sideX {
		t.Fatalf("边长 %d 不是模块宽度 %d 的整数倍", sideX, s)
	}
	if !module(n-1, 0) || !module(0, n-1) {
		t.Errorf("另外两个定位图案位置不对（共 %d 个模块）", n)
	}
	// 空白留边：二维码外一圈没有墨迹
	if _, _, _, _, outer := inkBounds(p.img, image.Rect(minX-4, minY-4, maxX+5, maxY+5)); !outer {
		t.Fatal("检查留边时出错")
	}
	for _, pt := range [][2]int{{minX - 2, minY + sideX/2}, {maxX + 2, minY + sideX/2}, {minX + sideX/2, minY - 2}, {minX + sideX/2, maxY + 2}} {
		if p.img.GrayAt(pt[0], pt[1]).Y < 200 {
			t.Errorf("留边里有墨迹: %v", pt)
		}
	}
}

func TestDrawPhonePage(t *testing.T) {
	p := newTestPainter(t)
	m := SampleModel()
	m.Page = "phone"
	hits := p.Draw(m)
	if len(hits) != 2 || hits[0].Act != "back" || hits[1].Act != "exit" {
		t.Fatalf("手机页的可点击区域不对: %+v", hits)
	}
	if hitTest(hits, Tap{100, 1380}) == nil || hitTest(hits, Tap{900, 1380}) == nil {
		t.Errorf("页脚两个按钮的位置点不到")
	}
	_, _, minY, maxY, any := inkBounds(p.img, image.Rect(0, 0, W, H))
	if !any || minY < 30 || maxY > H-30 {
		t.Errorf("页面墨迹范围异常: y %d..%d", minY, maxY)
	}
	// 地址和口令必须画在二维码下面
	_, _, qy0, qy1, _ := inkBounds(p.img, image.Rect(200, 130, W-200, 610))
	_, _, ay0, _, hasAddr := inkBounds(p.img, image.Rect(0, qy1+10, W, H-120))
	if !hasAddr || ay0 <= qy1 {
		t.Errorf("二维码（y %d..%d）下面没有画出地址和口令（起点 y=%d）", qy0, qy1, ay0)
	}

	// 没有 Wi-Fi 时的提示
	m.PhoneAddr = ""
	p.Draw(m)
	_, _, _, _, noWifi := inkBounds(p.img, image.Rect(M, 170, W-M, 230))
	if !noWifi {
		t.Errorf("没连 Wi-Fi 时没有画出提示")
	}
}

func TestTodoHeaderHasPhoneButton(t *testing.T) {
	p := newTestPainter(t)
	m := SampleModel()
	m.Page = "main"
	hits := p.Draw(m)
	var phone *Hit
	for i := range hits {
		if hits[i].Act == "phone" {
			phone = &hits[i]
		}
	}
	if phone == nil {
		t.Fatal("看板页没有「手机编辑」按钮")
	}
	// 按钮在待办标题那一行的最右边：170 宽的框，点击区域比框四周各大 10 像素
	r := phone.R
	if r.Max.X != W-M+10 || r.Min.X != W-M-170-10 {
		t.Errorf("按钮位置不对: %v", r)
	}
	cx := (r.Min.X + r.Max.X) / 2
	bx0, bx1, _, _, _ := inkBounds(p.img, image.Rect(r.Min.X-4, r.Min.Y-4, r.Max.X+4, r.Max.Y+4))
	if bx0 > cx-70 || bx1 < cx+70 {
		t.Errorf("按钮没有落在点击区域中间: 墨迹 x %d..%d，中心 %d", bx0, bx1, cx)
	}
}
