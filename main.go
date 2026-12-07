// Life Dashboard 的 Paperwhite 3 移植版：天气、时钟、待办、新闻，全部在 Kindle 本机运行。
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Model 一屏看板需要的全部数据。
type Model struct {
	Now      time.Time
	Lunar    Lunar
	Fest     string
	Term     string // 今天交节的节气，没有则空
	Weather  *Weather
	WxErr    string
	Sources  []NewsSource
	News     [][]NewsItem
	NewsAt   []time.Time
	NewsErr  []string
	NewsSrc  int
	Todos    []Todo
	Battery  int
	Charging bool
	Updated  time.Time
	Notice   string
	TouchOK  bool
	// Page 是当前显示的页面：main 是看板，phone 是「手机编辑」的二维码页。
	Page string
	// PhoneAddr 是手机上要输入的地址（Kindle 的局域网 IP 加端口），PhoneAddr 是空串表示没连 Wi-Fi。
	PhoneAddr string
	// PhoneCode 是手机编辑页的口令，也是网址路径的一部分。
	PhoneCode string
	// PhoneErr 是手机编辑服务没起来的原因，正常为空。
	PhoneErr string
	// Dirty 表示后台有改动影响了屏幕内容，主循环据此重画。
	Dirty bool
}

func newModel(sources []NewsSource) *Model {
	if len(sources) == 0 {
		sources = defaultSources
	}
	return &Model{
		Sources: sources,
		News:    make([][]NewsItem, len(sources)),
		NewsAt:  make([]time.Time, len(sources)),
		NewsErr: make([]string, len(sources)),
		Updated: time.Now(),
	}
}

func (m *Model) refreshClock(now time.Time) {
	m.Now = now.In(cst)
	m.Lunar = SolarToLunar(m.Now)
	m.Fest = m.Lunar.Festival()
	if m.Fest == "" {
		m.Fest = solarFestival(m.Now.Month(), m.Now.Day())
	}
	m.Term = SolarTermOn(m.Now)
}

// DateTags 农历后面跟着的小标签：今天的节气、节日。
func (m *Model) DateTags() []string {
	var tags []string
	if m.Term != "" {
		tags = append(tags, "今日"+m.Term)
	}
	if m.Fest != "" {
		tags = append(tags, m.Fest)
	}
	return tags
}

// loadProxy 读取 proxy.txt：第一个有效行是代理地址，可写成 host:port 或带 http:// 前缀。
// BBC、纽约时报这类站点在当前网络下直连不通，需要代理时把地址写在这个文件里。
func loadProxy(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, raw := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.Contains(line, "://") {
			line = "http://" + line
		}
		return line
	}
	return ""
}

func hitTest(hits []Hit, t Tap) *Hit {
	for i := len(hits) - 1; i >= 0; i-- {
		if t.X >= hits[i].R.Min.X && t.X < hits[i].R.Max.X && t.Y >= hits[i].R.Min.Y && t.Y < hits[i].R.Max.Y {
			return &hits[i]
		}
	}
	return nil
}

func shortErr(err error) string {
	s := err.Error()
	r := []rune(s)
	if len(r) > 48 {
		r = r[:48]
	}
	return strings.TrimSpace(string(r))
}

func loadTodos(path string) []Todo {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseTodos(string(data))
}

func saveTodos(path string, ts []Todo) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(formatTodos(ts)), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func fetchNews(client *http.Client, src NewsSource) ([]NewsItem, error) {
	// html: 开头的来源抓网页，其余按 RSS/Atom 订阅解析
	if strings.HasPrefix(src.URL, "html:") {
		return fetchHTML(client, src)
	}
	return fetchRSS(client, src)
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// inkReport 统计每一横带有多少像素被画上了东西，用来在没有屏幕的情况下检查排版。
func inkReport(img *image.Gray) string {
	b := img.Bounds()
	var sb strings.Builder
	minX, maxX, minY, maxY := b.Max.X, -1, b.Max.Y, -1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.GrayAt(x, y).Y < 128 {
				row++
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
			}
		}
		if row > 0 {
			fmt.Fprintf(&sb, "y=%4d..%4d  ink=%d\n", y, y, row)
		}
	}
	return fmt.Sprintf("ink bbox: x %d..%d, y %d..%d\nnon-empty rows: %d", minX, maxX, minY, maxY, strings.Count(sb.String(), "\n"))
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("executable: %v", err)
	}
	dirDefault := filepath.Dir(exe)
	preview := flag.String("preview", "", "render a dashboard to this PNG and exit")
	icon := flag.String("icon", "", "write the launcher icon PNG to this path and exit")
	live := flag.Bool("live", false, "with -preview: fetch real weather and news first")
	page := flag.String("page", "main", "with -preview: page to render, main or phone")
	dir := flag.String("dir", dirDefault, "data directory: fonts/, todos.txt")
	testSec := flag.Int("test-seconds", 0, "exit automatically after N seconds (for testing)")
	flag.Parse()
	log.Printf("life dashboard starting, dir=%s", *dir)

	p, err := NewPainter(filepath.Join(*dir, "fonts", "SourceHanSansCN-Regular.otf"),
		filepath.Join(*dir, "fonts", "SourceHanSansCN-Bold.otf"))
	if err != nil {
		log.Fatalf("font: %v", err)
	}

	if *icon != "" {
		if err := savePNG(*icon, p.AppIcon()); err != nil {
			log.Fatalf("icon: %v", err)
		}
		log.Printf("icon written to %s", *icon)
		return
	}

	if *preview != "" {
		m := SampleModel()
		m.Page = *page
		if *live {
			client := newClient()
			if w, err := fetchWeather(client); err == nil {
				m.Weather = w
			} else {
				log.Printf("live weather: %v", err)
			}
			for i := range m.Sources {
				if items, err := fetchNews(client, m.Sources[i]); err == nil {
					m.News[i] = items
				} else {
					log.Printf("live news %s: %v", m.Sources[i].Name, err)
				}
			}
			m.refreshClock(time.Now())
		}
		start := time.Now()
		p.Draw(m)
		log.Printf("draw took %s", time.Since(start))
		if err := savePNG(*preview, p.img); err != nil {
			log.Fatalf("preview: %v", err)
		}
		log.Printf("preview written to %s\n%s", *preview, inkReport(p.img))
		return
	}

	run(p, *dir, *testSec)
}

// run 是设备上的主循环：取数据、每分钟重画、响应点击。
func run(p *Painter, dir string, testSec int) {
	taps, touchErr := openTouch()
	if touchErr != nil {
		log.Printf("touch unavailable: %v", touchErr)
	}
	todoPath := filepath.Join(dir, "todos.txt")
	sources := loadSources(filepath.Join(dir, "news.txt"))
	m := newModel(sources)
	for _, s := range sources {
		log.Printf("news source: %s", s.Name)
	}
	m.Todos = loadTodos(todoPath)
	m.Battery, m.Charging = readBattery()
	m.TouchOK = touchErr == nil
	m.Page = "main"
	if ip := lanAddr(); ip != "" {
		m.PhoneAddr = ip + ":" + phonePort
		log.Printf("lan address %s", m.PhoneAddr)
	}
	m.PhoneCode = loadToken(filepath.Join(dir, "token.txt"))

	if proxy := loadProxy(filepath.Join(dir, "proxy.txt")); proxy != "" {
		os.Setenv("HTTPS_PROXY", proxy)
		os.Setenv("HTTP_PROXY", proxy)
		log.Printf("using proxy from proxy.txt")
	}
	client := newClient()
	updates := make(chan func(*Model), 16)
	// 后台的取数、手机网页的读写，都把「对数据的修改」排到主循环里执行，避免和绘制同时改数据。
	// 改了屏幕上看得到的东西，就把 m.Dirty 置为 true，主循环据此决定要不要重画；
	// 手机只是读取列表时不会重画，免得白刷一次屏。
	withModel := func(f func(*Model)) {
		done := make(chan struct{})
		updates <- func(m *Model) {
			f(m)
			close(done)
		}
		<-done
	}
	// noticeUntil 是页脚提示语的失效时间
	var noticeUntil time.Time
	hub := &phoneHub{
		token: m.PhoneCode,
		get: func() []Todo {
			var out []Todo
			withModel(func(m *Model) { out = append(out, m.Todos...) })
			return out
		},
		set: func(ts []Todo) error {
			var err error
			withModel(func(m *Model) {
				if e := saveTodos(todoPath, ts); e != nil {
					err = e
					return
				}
				m.Todos = ts
				m.Dirty = true
				m.Notice, noticeUntil = "手机已更新待办", time.Now().Add(6*time.Second)
			})
			return err
		},
	}
	// 服务起不来（比如端口被另一个看板占着）时，把原因显示在扫码页上
	go func() {
		err := servePhone(hub)
		log.Printf("phone editor stopped: %v", err)
		withModel(func(m *Model) {
			m.PhoneErr = shortErr(err)
			m.Dirty = true
		})
	}()
	fetchWeatherNow := func() {
		go func() {
			w, err := fetchWeather(client)
			updates <- func(m *Model) {
				m.Dirty = true
				if err != nil {
					m.WxErr = shortErr(err)
					log.Printf("weather: %v", err)
					return
				}
				m.Weather, m.WxErr, m.Updated = w, "", time.Now()
				log.Printf("weather ok: %.1fC code %d", w.Temp, w.Code)
			}
		}()
	}
	fetchNewsNow := func(i int) {
		go func() {
			items, err := fetchNews(client, m.Sources[i])
			updates <- func(m *Model) {
				m.Dirty = true
				if err != nil {
					m.NewsErr[i] = shortErr(err)
					log.Printf("news %s: %v", m.Sources[i].Name, err)
					return
				}
				m.News[i], m.NewsErr[i], m.NewsAt[i], m.Updated = items, "", time.Now(), time.Now()
				log.Printf("news ok: %s, %d items", m.Sources[i].Name, len(items))
			}
		}()
	}
	fetchAll := func() {
		fetchWeatherNow()
		for i := range m.Sources {
			fetchNewsNow(i)
		}
	}
	fetchAll()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	var hits []Hit
	first, lastMinute := true, -1
	lastFlash := time.Now()
	weatherDue, newsDue := time.Now().Add(30*time.Minute), time.Now().Add(60*time.Minute)
	var deadline time.Time
	switch {
	case testSec > 0:
		deadline = time.Now().Add(time.Duration(testSec) * time.Second)
		log.Printf("test mode: will exit at %s", deadline.Format("15:04:05"))
	case touchErr != nil:
		deadline = time.Now().Add(10 * time.Minute)
		log.Printf("no touch input: will exit by itself at %s", deadline.Format("15:04:05"))
	}

	for exit := false; !exit; {
		now := time.Now()
		redraw, flash := false, false
		if now.Minute() != lastMinute {
			lastMinute = now.Minute()
			m.refreshClock(now)
			m.Battery, m.Charging = readBattery()
			keepAwake()
			redraw = true
			if now.Sub(lastFlash) >= 10*time.Minute {
				flash, lastFlash = true, now
			}
			if m.Notice != "" && now.After(noticeUntil) {
				m.Notice = ""
			}
			if now.After(weatherDue) {
				fetchWeatherNow()
				weatherDue = now.Add(30 * time.Minute)
			}
			if now.After(newsDue) {
				for i := range m.Sources {
					fetchNewsNow(i)
				}
				newsDue = now.Add(60 * time.Minute)
			}
		}

		select {
		case f := <-updates:
			f(m)
			// 已经排队的其它更新一起处理完再重画，免得开机时连着刷新好几次屏
		drain:
			for {
				select {
				case f := <-updates:
					f(m)
				default:
					break drain
				}
			}
			redraw = redraw || m.Dirty
			m.Dirty = false
		case tap, ok := <-taps:
			if !ok {
				// 触摸设备读出错，通道已关闭：停掉这条分支，10 分钟后自动退出，
				// 否则界面还亮着但已经点不动了。
				log.Printf("touch input lost")
				taps = nil
				m.TouchOK = false
				if deadline.IsZero() {
					deadline = time.Now().Add(10 * time.Minute)
				}
				redraw = true
				break
			}
			log.Printf("tap %d,%d", tap.X, tap.Y)
			switch h := hitTest(hits, tap); {
			case h == nil:
			case h.Act == "exit":
				log.Printf("exit tapped")
				exit = true
			case h.Act == "refresh":
				fetchAll()
				m.Notice, noticeUntil = "正在更新…", time.Now().Add(20*time.Second)
			case h.Act == "src":
				m.NewsSrc = (m.NewsSrc + 1) % len(m.Sources)
				redraw = true
			case h.Act == "phone":
				m.Page = "phone"
				redraw = true
			case h.Act == "back":
				m.Page = "main"
				redraw = true
			case h.Act == "todo" && h.Idx >= 0 && h.Idx < len(m.Todos):
				m.Todos[h.Idx].Done = !m.Todos[h.Idx].Done
				if err := saveTodos(todoPath, m.Todos); err != nil {
					m.Notice, noticeUntil = "保存失败："+shortErr(err), time.Now().Add(8*time.Second)
					log.Printf("save todos: %v", err)
				} else {
					m.Notice, noticeUntil = "已保存", time.Now().Add(4*time.Second)
				}
				redraw = true
			}
		case <-tick.C:
		case s := <-sig:
			log.Printf("received %v, exiting", s)
			exit = true
		}

		if redraw || first {
			started := time.Now()
			m.Now = time.Now().In(cst)
			hits = p.Draw(m)
			if err := showScreen(fbinkPath(), p.img, flash || first); err != nil {
				log.Printf("show: %v", err)
			}
			log.Printf("drawn in %s", time.Since(started))
			first = false
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			log.Printf("time limit reached, exiting")
			exit = true
		}
	}
	log.Printf("life dashboard stopped")
}

// SampleModel 预览用的示例数据。
func SampleModel() *Model {
	m := newModel(defaultSources)
	m.refreshClock(time.Date(2026, 12, 7, 14, 32, 0, 0, cst))
	m.Weather = &Weather{Temp: -3.2, Feels: -8.5, Humidity: 42, Wind: 12.4, Code: 2,
		Updated: time.Date(2026, 12, 7, 14, 30, 0, 0, cst)}
	for i, c := range []struct {
		code   int
		hi, lo float64
	}{{2, 2, -6}, {0, 4, -7}, {61, 3, -3}, {3, 5, -2}, {71, 0, -8}, {1, 3, -9}, {0, 6, -5}} {
		m.Weather.Daily = append(m.Weather.Daily, Daily{
			Date: time.Date(2026, 12, 7+i, 0, 0, 0, 0, cst), Code: c.code, Hi: c.hi, Lo: c.lo,
		})
	}
	m.News[0] = []NewsItem{ // 量子位 · AI
		{Title: "百万美金掀翻大模型牌桌！这家AI初创让搞模型不再是大厂专利"},
		{Title: "DeepSeek爆改成循环Transformer！4张GPU就能循环8轮"},
		{Title: "黄仁勋，硅谷最后的古典CEO，站在二次出局路口"},
		{Title: "Claude预训练loss曲线公开！烧掉的算力远低预期"},
		{Title: "人形机器人进厂打工半年，真实效率数据曝光"},
		{Title: "开源视觉模型新王者？基准全面领先"},
	}
	m.News[1] = []NewsItem{ // IT之家
		{Title: "英国将于 2027 年底废除纸质股票，全面转向数字化交易"},
		{Title: "微软 Win11 改进文件夹被占用弹窗：将直接显示占用程序名称"},
		{Title: "韩国首尔市长吴世勋到访深圳，考察亿航空中交通、小马智行自动驾驶"},
		{Title: "本田汽车将时隔 6 年更换社长：四竈真人接任"},
		{Title: "小米全新平板通过 3C 认证，支持百瓦快充"},
		{Title: "华为发布新一代鸿蒙生态设备"},
	}
	m.News[2] = []NewsItem{ // TechCrunch AI
		{Title: "Vibe-coding startup Anything shuts down its AI app builder"},
		{Title: "SNL lampoons the bipartisan whoopass of Jensen Huang Senate hearing"},
		{Title: "Pangram CEO says we should not pretend its AI detector is infallible"},
		{Title: "Attorney General Todd Blanche does not think Nvidia committed any crimes"},
		{Title: "OpenAI and Anthropic found weaknesses in internet cryptography"},
		{Title: "AI agents get their own app store"},
	}
	m.News[3] = []NewsItem{ // The Verge AI
		{Title: "Apple could build an App Store for AI agents"},
		{Title: "YouTube is demonetizing AI music"},
		{Title: "OpenAI and Anthropic found weaknesses in internet cryptography"},
		{Title: "Brooklyn art space faces backlash after hosting Palantir holiday party"},
		{Title: "Theoretical physicists brace for AI impact"},
		{Title: "AI agents get their own app store"},
	}
	m.Todos = []Todo{{Text: "给花浇水"}, {Text: "去图书馆还书"}, {Text: "买牛奶和鸡蛋"}, {Text: "洗衣服", Done: true}}
	m.Battery, m.Charging = 87, false
	m.TouchOK = true
	m.Page = "main"
	m.PhoneAddr = "192.168.1.20:" + phonePort
	m.PhoneCode = "TESTCODE1"
	m.Updated = m.Now
	return m
}

// AppIcon 生成首页入口用的图标。尺寸与设备上 KOReader 的入口图标一致（938×1432）。
func (p *Painter) AppIcon() *image.Gray {
	saved := p.img
	const iw, ih = 938, 1432
	p.img = image.NewGray(image.Rect(0, 0, iw, ih))
	defer func() { p.img = saved }()
	p.clear()
	p.box(30, 30, iw-30, ih-30, 8, 0)
	p.box(56, 56, iw-56, ih-56, 3, 0)
	p.textCentered("明日看板", iw/2, 440, 190, true, 0)
	p.textCentered("Tomorrow Dashboard", iw/2, 710, 62, false, 90)
	p.textCentered("Kindle Paperwhite 3", iw/2, 810, 40, false, 150)
	return p.img
}
