package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"sort"
	"strconv"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// 画布：Paperwhite 3 的原生分辨率。
const (
	W = 1072
	H = 1448
	M = 56 // 左右页边距
)

// Hit 一个可点击区域。
type Hit struct {
	R   image.Rectangle
	Act string // exit / refresh / src / todo
	Idx int
}

type faceKey struct {
	size int
	bold bool
}

// Painter 往一张灰度图上排字和画简单图形。
type Painter struct {
	img    *image.Gray
	fonts  map[bool]*opentype.Font
	faces  map[faceKey]font.Face
	shades map[uint8]*image.Uniform
}

func NewPainter(regularPath, boldPath string) (*Painter, error) {
	p := &Painter{
		img:    image.NewGray(image.Rect(0, 0, W, H)),
		fonts:  map[bool]*opentype.Font{},
		faces:  map[faceKey]font.Face{},
		shades: map[uint8]*image.Uniform{},
	}
	for _, f := range []struct {
		path string
		bold bool
	}{{regularPath, false}, {boldPath, true}} {
		data, err := os.ReadFile(f.path)
		if err != nil {
			return nil, err
		}
		ft, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.path, err)
		}
		p.fonts[f.bold] = ft
	}
	return p, nil
}

func (p *Painter) uniform(shade uint8) *image.Uniform {
	if u, ok := p.shades[shade]; ok {
		return u
	}
	u := image.NewUniform(color.Gray{Y: shade})
	p.shades[shade] = u
	return u
}

func (p *Painter) face(size int, bold bool) font.Face {
	k := faceKey{size, bold}
	if f, ok := p.faces[k]; ok {
		return f
	}
	face, err := opentype.NewFace(p.fonts[bold], &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		panic(err)
	}
	p.faces[k] = face
	return face
}

func (p *Painter) clear() {
	draw.Draw(p.img, p.img.Bounds(), p.uniform(255), image.Point{}, draw.Src)
}

// text 以 yTop 为汉字字身的顶端写字，返回排版宽度（像素）。
func (p *Painter) text(s string, x, yTop, size int, bold bool, shade uint8) int {
	if s == "" {
		return 0
	}
	d := &font.Drawer{
		Dst:  p.img,
		Src:  p.uniform(shade),
		Face: p.face(size, bold),
		Dot:  fixed.P(x, yTop+size*88/100),
	}
	d.DrawString(s)
	return d.MeasureString(s).Ceil()
}

func (p *Painter) textWidth(s string, size int, bold bool) int {
	if s == "" {
		return 0
	}
	d := &font.Drawer{Face: p.face(size, bold)}
	return d.MeasureString(s).Ceil()
}

func (p *Painter) textRight(s string, xRight, yTop, size int, bold bool, shade uint8) {
	p.text(s, xRight-p.textWidth(s, size, bold), yTop, size, bold, shade)
}

func (p *Painter) textCentered(s string, cx, yTop, size int, bold bool, shade uint8) {
	p.text(s, cx-p.textWidth(s, size, bold)/2, yTop, size, bold, shade)
}

// fit 截断过长的文字，末尾补省略号。
func (p *Painter) fit(s string, maxW, size int, bold bool) string {
	if p.textWidth(s, size, bold) <= maxW {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && p.textWidth(string(r)+"…", size, bold) > maxW {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (p *Painter) fillRect(x0, y0, x1, y1 int, shade uint8) {
	draw.Draw(p.img, image.Rect(x0, y0, x1, y1), p.uniform(shade), image.Point{}, draw.Src)
}

func (p *Painter) hline(x0, x1, y int, shade uint8) {
	p.fillRect(min(x0, x1), y, max(x0, x1), y+1, shade)
}

// box 画空心方框，t 是线宽。
func (p *Painter) box(x0, y0, x1, y1, t int, shade uint8) {
	p.fillRect(x0, y0, x1, y0+t, shade)
	p.fillRect(x0, y1-t, x1, y1, shade)
	p.fillRect(x0, y0, x0+t, y1, shade)
	p.fillRect(x1-t, y0, x1, y1, shade)
}

// ---------- 带抗锯齿的小图形 ----------

// mask 是一张超采样的覆盖率图，缩小后贴到画布上就是抗锯齿图形。
type mask struct {
	n int
	a []float64
}

func newMask(n int) *mask { return &mask{n: n, a: make([]float64, n*n)} }

func (m *mask) span(y int, xa, xb float64) {
	if y < 0 || y >= m.n || xb <= xa {
		return
	}
	lo, hi := int(math.Floor(xa)), int(math.Ceil(xb))
	for x := lo; x <= hi; x++ {
		if x < 0 || x >= m.n {
			continue
		}
		cov := math.Min(float64(x+1), xb) - math.Max(float64(x), xa)
		if cov > 0 && cov > m.a[y*m.n+x] {
			m.a[y*m.n+x] = cov
		}
	}
}

func (m *mask) circle(cx, cy, r float64) {
	for y := int(math.Floor(cy - r)); y <= int(math.Ceil(cy+r)); y++ {
		dy := float64(y) + 0.5 - cy
		if d := r*r - dy*dy; d > 0 {
			h := math.Sqrt(d)
			m.span(y, cx-h, cx+h)
		}
	}
}

func (m *mask) rect(x0, y0, x1, y1 float64) {
	for y := int(math.Floor(y0)); y < int(math.Ceil(y1)); y++ {
		m.span(y, x0, x1)
	}
}

// poly 用扫描线填充简单多边形（奇偶规则）。
func (m *mask) poly(pts [][2]float64) {
	n := len(pts)
	if n < 3 {
		return
	}
	ys := make([]float64, n)
	minY, maxY := pts[0][1], pts[0][1]
	for i, pt := range pts {
		ys[i] = pt[1]
		minY = math.Min(minY, pt[1])
		maxY = math.Max(maxY, pt[1])
	}
	xs := make([]float64, 0, n)
	for y := int(math.Floor(minY)); y <= int(math.Ceil(maxY)); y++ {
		yc := float64(y) + 0.5
		xs = xs[:0]
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			if (ys[i] <= yc && yc < ys[j]) || (ys[j] <= yc && yc < ys[i]) {
				t := (yc - ys[i]) / (ys[j] - ys[i])
				xs = append(xs, pts[i][0]+t*(pts[j][0]-pts[i][0]))
			}
		}
		sort.Float64s(xs)
		for k := 0; k+1 < len(xs); k += 2 {
			m.span(y, xs[k], xs[k+1])
		}
	}
}

func (m *mask) line(x0, y0, x1, y1, w float64) {
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	if l == 0 {
		m.circle(x0, y0, w/2)
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	m.poly([][2]float64{{x0 + nx, y0 + ny}, {x1 + nx, y1 + ny}, {x1 - nx, y1 - ny}, {x0 - nx, y0 - ny}})
	m.circle(x0, y0, w/2)
	m.circle(x1, y1, w/2)
}

// blit 把超采样图按 ss 倍缩小后叠到画布 (ox, oy) 处，只允许越叠越深。
func (p *Painter) blit(m *mask, ss, ox, oy int, shade uint8) {
	n := m.n / ss
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			sum := 0.0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					sum += m.a[(y*ss+sy)*m.n+x*ss+sx]
				}
			}
			if sum <= 0 {
				continue
			}
			g := uint8(255 - sum/float64(ss*ss)*(255-float64(shade)) + 0.5)
			tx, ty := ox+x, oy+y
			if tx < 0 || ty < 0 || tx >= W || ty >= H {
				continue
			}
			if old := p.img.GrayAt(tx, ty).Y; g < old {
				p.img.SetGray(tx, ty, color.Gray{Y: g})
			}
		}
	}
}

// weatherIcon 以 (cx, cy) 为中心画一个 size 像素的天气图标。
func (p *Painter) weatherIcon(kind string, cx, cy, size int) {
	const ss = 4
	m := newMask(size * ss)
	u := float64(size * ss)
	c := func(x, y, r float64) { m.circle(x*u, y*u, r*u) }
	rc := func(x0, y0, x1, y1 float64) { m.rect(x0*u, y0*u, x1*u, y1*u) }
	ln := func(x0, y0, x1, y1, w float64) { m.line(x0*u, y0*u, x1*u, y1*u, w*u) }
	pg := func(v ...float64) {
		pts := make([][2]float64, len(v)/2)
		for i := range pts {
			pts[i] = [2]float64{v[2*i] * u, v[2*i+1] * u}
		}
		m.poly(pts)
	}
	cloud := func(qx, qy, k float64) {
		c(qx-0.16*k, qy+0.04*k, 0.14*k)
		c(qx, qy-0.07*k, 0.20*k)
		c(qx+0.18*k, qy, 0.16*k)
		rc(qx-0.16*k, qy+0.02*k, qx+0.18*k, qy+0.18*k)
	}
	switch kind {
	case "sun":
		c(0.5, 0.5, 0.20)
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			ln(0.5+0.30*math.Cos(a), 0.5+0.30*math.Sin(a), 0.5+0.44*math.Cos(a), 0.5+0.44*math.Sin(a), 0.07)
		}
	case "suncloud":
		c(0.34, 0.34, 0.14)
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			ln(0.34+0.21*math.Cos(a), 0.34+0.21*math.Sin(a), 0.34+0.31*math.Cos(a), 0.34+0.31*math.Sin(a), 0.05)
		}
		cloud(0.60, 0.62, 0.95)
	case "cloud":
		cloud(0.5, 0.60, 1.15)
	case "fog":
		for i, y := range []float64{0.34, 0.48, 0.62, 0.76} {
			shift := float64(i%2) * 0.06
			ln(0.22+shift, y, 0.78-shift, y, 0.09)
		}
	case "rain":
		cloud(0.5, 0.44, 0.95)
		ln(0.40, 0.72, 0.34, 0.92, 0.06)
		ln(0.53, 0.72, 0.47, 0.92, 0.06)
		ln(0.66, 0.72, 0.60, 0.92, 0.06)
	case "snow":
		cloud(0.5, 0.44, 0.95)
		c(0.40, 0.80, 0.045)
		c(0.53, 0.89, 0.045)
		c(0.66, 0.79, 0.045)
	case "storm":
		cloud(0.5, 0.42, 0.95)
		pg(0.52, 0.60, 0.40, 0.78, 0.49, 0.78, 0.44, 0.97, 0.62, 0.72, 0.53, 0.72, 0.60, 0.60)
	default:
		cloud(0.5, 0.60, 1.15)
	}
	p.blit(m, ss, cx-size/2, cy-size/2, 0)
}

// checkMark 在方框 (x, y, s) 里画对勾。
func (p *Painter) checkMark(x, y, s int, shade uint8) {
	const ss = 4
	m := newMask(s * ss)
	u := float64(s * ss)
	m.line(0.20*u, 0.54*u, 0.42*u, 0.76*u, 0.12*u)
	m.line(0.42*u, 0.76*u, 0.82*u, 0.28*u, 0.12*u)
	p.blit(m, ss, x, y, shade)
}

var weekdays = []string{"日", "一", "二", "三", "四", "五", "六"}

// Draw 按模型画整屏，返回所有可点击区域。
func (p *Painter) Draw(m *Model) []Hit {
	p.clear()
	if m.Page == "phone" {
		return p.drawPhone(m)
	}
	var hits []Hit
	now := m.Now

	// ---------- 页眉：日期 / 星期 / 农历 / 节气节日 / 时钟 / 电量 ----------
	p.fillRect(M, 24, W-M, 70, 28)
	p.text("明日看板", M+16, 29, 30, true, 255)
	p.textRight("Tomorrow Dashboard", W-M-16, 32, 26, false, 255)
	dateTxt := fmt.Sprintf("%d月%d日", int(now.Month()), now.Day())
	p.text(dateTxt, M, 82, 66, true, 0)
	p.text("星期"+weekdays[now.Weekday()], M+p.textWidth(dateTxt, 66, true)+24, 114, 34, false, 90)
	clockTxt := fmt.Sprintf("%02d:%02d", now.Hour(), now.Minute())
	p.textRight(clockTxt, W-M, 86, 100, true, 0)
	// 农历单独占一行、用大字；放不下的节气/节日标签自动省略
	rightLimit := W - M - p.textWidth(clockTxt, 100, true) - 48
	lx := M + p.text("农历", M, 168, 32, false, 130) + 14
	lx += p.text(m.Lunar.String(), lx, 160, 44, true, 0) + 22
	for _, tag := range m.DateTags() {
		w := p.textWidth(tag, 34, false)
		if lx+w > rightLimit {
			break
		}
		lx += p.text(tag, lx, 168, 34, false, 90) + 20
	}
	batt := fmt.Sprintf("%d%%", m.Battery)
	if m.Charging {
		batt = "充电中 " + batt
	}
	p.textRight(batt, W-M, 192, 32, false, 110)
	p.hline(M, W-M, 236, 0)
	y := 252

	// ---------- 天气 ----------
	if wd := m.Weather; wd != nil {
		p.text(City.Name+" · 天气 / Weather", M, y, 34, true, 90)
		p.textRight("更新 "+wd.Updated.In(cst).Format("15:04"), W-M, y+4, 28, false, 150)
		yb := y + 44
		tw := p.text(fmt.Sprintf("%d°", int(math.Round(wd.Temp))), M, yb, 130, true, 0)
		tx := M + tw + 44
		p.text(wmoText(wd.Code), tx, yb+12, 56, true, 0)
		detail := fmt.Sprintf("体感 %d°   湿度 %d%%   风 %d km/h",
			int(math.Round(wd.Feels)), wd.Humidity, int(math.Round(wd.Wind)))
		p.text(detail, tx, yb+84, 32, false, 90)
		ys := yb + 150
		colW := (W - 2*M) / 7
		for i, d := range wd.Daily {
			if i >= 7 {
				break
			}
			cx := M + colW*i + colW/2
			label := "周" + weekdays[d.Date.Weekday()]
			if sameDay(d.Date, now) {
				label = "今天"
			}
			p.textCentered(label, cx, ys, 30, false, 90)
			p.textCentered(LunarDayLabel(d.Date), cx, ys+34, 26, false, 150)
			p.weatherIcon(wmoIcon(d.Code), cx, ys+66+28, 56)
			p.textCentered(fmt.Sprintf("%d° %d°", int(math.Round(d.Hi)), int(math.Round(d.Lo))), cx, ys+128, 28, false, 0)
		}
		y = ys + 170
	} else {
		p.text(City.Name+" · 天气 / Weather", M, y, 34, true, 90)
		msg := "正在获取…"
		if m.WxErr != "" {
			msg = "暂时拿不到天气（" + m.WxErr + "），稍后自动重试"
		}
		p.text(p.fit(msg, W-2*M-390, 30, false), M+390, y+4, 30, false, 130)
		y += 60
	}
	p.hline(M, W-M, y, 200)
	y += 28

	// ---------- 待办 ----------
	footerTop := H - 96
	order := todoOrder(m.Todos)
	maxRows := 4
	if n := len(order); n > maxRows {
		order = order[:maxRows]
	}
	heading := "待办清单 / Todo List"
	hx := M + p.text(heading, M, y+4, 32, true, 0) + 24
	if hidden := len(m.Todos) - len(order); hidden > 0 {
		p.text(fmt.Sprintf("另有 %d 项 / %d more", hidden, hidden), hx, y+10, 24, false, 95)
	}
	bx := W - M - 170
	p.fillRect(bx, y+1, bx+170, y+47, 38)
	p.textCentered("手机编辑 / Edit", bx+85, y+9, 22, true, 255)
	hits = append(hits, Hit{image.Rect(bx-10, y-10, W-M+10, y+58), "phone", 0})
	y += 50
	if len(order) == 0 {
		p.text("还没有待办 / No tasks yet", M, y+6, 30, false, 95)
		y += 52
	}
	for k, idx := range order {
		t := m.Todos[idx]
		ry := y + k*60
		if k%2 == 0 {
			p.fillRect(M, ry, W-M, ry+60, 242)
		}
		p.box(M+10, ry+9, M+52, ry+51, 3, 0)
		if t.Done {
			p.checkMark(M+10, ry+9, 42, 0)
		}
		shade := uint8(0)
		if t.Done {
			shade = 150
		}
		maxTxt := W - 2*M - 70
		s := p.fit(t.Text, maxTxt, 38, false)
		p.text(s, M+66, ry+10, 38, false, shade)
		if t.Done {
			tw := p.textWidth(s, 38, false)
			p.hline(M+66, M+66+tw, ry+10+20, 150)
		}
		hits = append(hits, Hit{image.Rect(M-8, ry, W-M+8, ry+60), "todo", idx})
	}
	y += len(order) * 60
	p.hline(M, W-M, y, 200)
	y += 28

	// ---------- 新闻 ----------
	sourceAction := "切换来源 / Switch source"
	newsWidth := W - 2*M - p.textWidth(sourceAction, 24, false) - 24
	p.text(p.fit("新闻 / News · "+m.Sources[m.NewsSrc].Name, newsWidth, 34, true), M, y, 34, true, 90)
	p.textRight(sourceAction, W-M, y+7, 24, false, 95)
	hits = append(hits, Hit{image.Rect(M-8, y-12, W-M+8, y+52), "src", 0})
	y += 52
	rowH := 52
	items := m.News[m.NewsSrc]
	if len(items) == 0 {
		msg := "正在获取…"
		if e := m.NewsErr[m.NewsSrc]; e != "" {
			msg = "暂时拿不到（" + e + "），稍后自动重试"
		}
		p.text(msg, M, y+6, 30, false, 130)
	}
	maxTitle := W - 2*M - 70
	for i, it := range items {
		ry := y + i*rowH
		if ry+rowH > footerTop-14 {
			break
		}
		p.textRight(strconv.Itoa(i+1), M+44, ry+8, 30, false, 130)
		p.text(p.fit(it.Title, maxTitle, 34, i < 3), M+66, ry+4, 34, i < 3, 0)
	}

	// ---------- 页脚 ----------
	fy := H - 96
	p.hline(M, W-M, fy-20, 200)
	p.button("刷新 / Refresh", M, fy)
	p.button("退出 / Exit", W-M-170, fy)
	hits = append(hits,
		Hit{image.Rect(M-8, fy-8, M+178, fy+68), "refresh", 0},
		Hit{image.Rect(W-M-178, fy-8, W-M+8, fy+68), "exit", 0},
	)
	status := "更新 " + m.Updated.In(cst).Format("15:04")
	if !m.TouchOK {
		status = "未检测到触摸，稍后自动退出 · " + status
	}
	if m.Notice != "" {
		status = m.Notice
	}
	p.textCentered(p.fit(status, W-2*M-380, 24, false), W/2, fy+3, 24, false, 95)
	p.textCentered("Designer WuZhen · www.alexzhenwu.com", W/2, fy+32, 20, false, 95)
	return hits
}

func (p *Painter) button(label string, x, y int) {
	p.box(x, y, x+170, y+60, 3, 0)
	p.textCentered(label, x+85, y+16, 24, false, 0)
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// todoOrder 待办显示顺序：未完成的在前，已完成的在后，各自保持文件里的顺序。
func todoOrder(ts []Todo) []int {
	var pending, done []int
	for i, t := range ts {
		if t.Done {
			done = append(done, i)
		} else {
			pending = append(pending, i)
		}
	}
	return append(pending, done...)
}
