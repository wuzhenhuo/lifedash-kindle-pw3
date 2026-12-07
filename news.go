package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
)

// NewsItem 一条新闻标题。
type NewsItem struct {
	Title string
}

// NewsSource 一个新闻来源（RSS / Atom 订阅地址）。
type NewsSource struct {
	Name string
	URL  string
}

const userAgent = "Mozilla/5.0 (Linux; Android 9; KFRAWI) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"

// defaultSources 设备上没有 news.txt 时使用的来源：AI 和科技。
// Hacker News AI 也试过，但它的服务器从国内时通时不通，没有放进默认。
var defaultSources = []NewsSource{
	{Name: "量子位 · AI", URL: "https://www.qbitai.com/feed"},
	{Name: "IT之家", URL: "https://www.ithome.com/rss/"},
	{Name: "TechCrunch AI", URL: "https://techcrunch.com/category/artificial-intelligence/feed/"},
	{Name: "The Verge AI", URL: "https://www.theverge.com/rss/ai-artificial-intelligence/index.xml"},
}

// loadSources 读取 news.txt：每行「名称=地址」，# 开头是注释。
// 地址是 RSS/Atom 订阅；写成 html:网页地址 则从网页上的文章链接里抓标题。
// 文件不存在或一条有效配置都没有时，用默认来源。
func loadSources(path string) []NewsSource {
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultSources
	}
	var out []NewsSource
	for _, raw := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, url, ok := strings.Cut(line, "=")
		name, url = strings.TrimSpace(name), strings.TrimSpace(url)
		target := strings.TrimPrefix(url, "html:")
		if ok && name != "" && strings.HasPrefix(target, "http") {
			out = append(out, NewsSource{Name: name, URL: url})
		}
	}
	if len(out) == 0 {
		return defaultSources
	}
	return out
}

var (
	anchorPattern    = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	hrefPattern      = regexp.MustCompile(`href\s*=\s*["']([^"']+)["']`)
	titleAttrPattern = regexp.MustCompile(`(?i)\btitle\s*=\s*["']([^"']*)["']`)
)

// fetchHTML 抓一个网页，从指向文章的链接（路径里带 /story）里取标题。
// 给没有 RSS 的站点用，比如联合早报。
func fetchHTML(client *http.Client, src NewsSource) ([]NewsItem, error) {
	page := strings.TrimPrefix(src.URL, "html:")
	req, err := http.NewRequest(http.MethodGet, page, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("http " + resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	seenHref, seenTitle := map[string]bool{}, map[string]bool{}
	var out []NewsItem
	for _, m := range anchorPattern.FindAllStringSubmatch(string(body), -1) {
		hm := hrefPattern.FindStringSubmatch(m[1])
		if hm == nil || len(out) >= 20 {
			continue
		}
		href := strings.SplitN(strings.ReplaceAll(hm[1], "&amp;", "&"), "?", 2)[0]
		if !strings.Contains(href, "/story") || seenHref[href] {
			continue
		}
		seenHref[href] = true
		title := ""
		if tm := titleAttrPattern.FindStringSubmatch(m[1]); tm != nil {
			title = tm[1]
		} else {
			title = m[2]
		}
		title = cleanTitle(title)
		n := []rune(title)
		// 太短的多半是导航文字，太长的多半不是标题
		if len(n) < 8 || len(n) > 80 || seenTitle[title] {
			continue
		}
		seenTitle[title] = true
		out = append(out, NewsItem{Title: title})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: 网页上没有找到文章标题", src.Name)
	}
	return out, nil
}

// feedDoc 同时兼容 RSS 2.0、Atom 和 RDF 三种常见订阅格式。
type feedDoc struct {
	Items []struct {
		Title string `xml:"title"`
	} `xml:"channel>item"`
	Entries []struct {
		Title string `xml:"title"`
	} `xml:"entry"`
	RDF []struct {
		Title string `xml:"title"`
	} `xml:"item"`
}

// tagPattern 匹配标题里常见的 HTML 标签。只认已知的标签名，
// 这样标题正文里被转义过的尖括号（例如「Second &lt;entry&gt;」）不会被当成标签删掉。
var tagPattern = regexp.MustCompile(`(?i)</?(?:a|abbr|b|bdi|bdo|br|code|del|div|em|font|h[1-6]|i|img|ins|li|mark|nl|ol|p|q|s|small|span|strike|strong|sub|sup|tt|u|ul|var)\b[^>]*>`)

// cleanTitle 去掉标题里的 HTML 标签和实体，压成一行。
func cleanTitle(s string) string {
	s = tagPattern.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

// fetchRSS 抓取并解析一个订阅地址，返回标题列表。
func fetchRSS(client *http.Client, src NewsSource) ([]NewsItem, error) {
	req, err := http.NewRequest(http.MethodGet, src.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("http " + resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	var doc feedDoc
	dec := xml.NewDecoder(bytes.NewReader(body))
	// 订阅源里常有不规范的 HTML 实体（&nbsp; 之类），放宽解析，之后统一还原。
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil && len(doc.Items) == 0 && len(doc.Entries) == 0 && len(doc.RDF) == 0 {
		return nil, err
	}
	var out []NewsItem
	add := func(t string) {
		if t = cleanTitle(t); t != "" && len(out) < 20 {
			out = append(out, NewsItem{Title: t})
		}
	}
	for _, it := range doc.Items {
		add(it.Title)
	}
	for _, e := range doc.Entries {
		add(e.Title)
	}
	for _, it := range doc.RDF {
		add(it.Title)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: 没有解析到条目", src.Name)
	}
	return out, nil
}

// 下面两个 JSON 接口保留着：B站热搜可以当备用来源，知乎日报目前条目太少不再默认使用。

type biliResponse struct {
	Code int `json:"code"`
	Data struct {
		List []struct {
			ShowName string `json:"show_name"`
			Keyword  string `json:"keyword"`
		} `json:"list"`
	} `json:"data"`
}

type zhihuResponse struct {
	Stories []struct {
		Title string `json:"title"`
	} `json:"stories"`
}

func getJSON(client *http.Client, url string, into any) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("http " + resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

// FetchBilibili 哔哩哔哩热搜词（JSON 接口，不走 RSS）。
func FetchBilibili(client *http.Client) ([]NewsItem, error) {
	var r biliResponse
	if err := getJSON(client, "https://app.bilibili.com/x/v2/search/trending/ranking?limit=20", &r); err != nil {
		return nil, err
	}
	if r.Code != 0 {
		return nil, fmt.Errorf("bilibili: code %d", r.Code)
	}
	var out []NewsItem
	for _, it := range r.Data.List {
		title := it.ShowName
		if title == "" {
			title = it.Keyword
		}
		if t := cleanTitle(title); t != "" {
			out = append(out, NewsItem{Title: t})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("bilibili: empty")
	}
	return out, nil
}

// FetchZhihu 知乎日报头条标题（JSON 接口，不走 RSS）。
func FetchZhihu(client *http.Client) ([]NewsItem, error) {
	var r zhihuResponse
	if err := getJSON(client, "https://news-at.zhihu.com/api/4/news/latest", &r); err != nil {
		return nil, err
	}
	var out []NewsItem
	for _, s := range r.Stories {
		if t := cleanTitle(s.Title); t != "" {
			out = append(out, NewsItem{Title: t})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("zhihu: empty")
	}
	return out, nil
}
