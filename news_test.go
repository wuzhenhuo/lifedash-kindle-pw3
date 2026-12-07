package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>x</title>
<item><title><![CDATA[MSRA全新开源Agent框架，一个bash跑赢御三家官方Harness]]></title></item>
<item><title>Attorney General doesn&#8217;t think&nbsp;Nvidia committed crimes</title></item>
<item><title>&lt;b&gt;加粗的&lt;/b&gt;标题 &amp; 实体</title></item>
<item><title><![CDATA[<em>斜体</em>的 <a href="https://example.com">链接</a>]]></title></item>
<item><title>第二 &lt;entry&gt; 保留尖括号</title></item>
<item><title>   </title></item>
</channel></rss>`

const sampleAtom = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom"><title>a</title>
<entry><title type="html">Apple could build an App Store for AI agents</title></entry>
<entry><title>Second &lt;entry&gt;</title></entry>
</feed>`

func TestFetchRSSFormats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "atom") {
			_, _ = w.Write([]byte(sampleAtom))
			return
		}
		_, _ = w.Write([]byte(sampleRSS))
	}))
	defer srv.Close()

	items, err := fetchRSS(srv.Client(), NewsSource{"rss", srv.URL + "/rss"})
	if err != nil {
		t.Fatalf("rss: %v", err)
	}
	want := []string{
		"MSRA全新开源Agent框架，一个bash跑赢御三家官方Harness",
		"Attorney General doesn’t think Nvidia committed crimes",
		"加粗的标题 & 实体",
		"斜体的 链接",
		"第二 <entry> 保留尖括号",
	}
	got := make([]string, len(items))
	for i, it := range items {
		got[i] = it.Title
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RSS 解析结果不对：\n得到 %q\n期望 %q", got, want)
	}

	items, err = fetchRSS(srv.Client(), NewsSource{"atom", srv.URL + "/atom"})
	if err != nil {
		t.Fatalf("atom: %v", err)
	}
	got = got[:0]
	for _, it := range items {
		got = append(got, it.Title)
	}
	if want := []string{"Apple could build an App Store for AI agents", "Second <entry>"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Atom 解析结果不对：\n得到 %q\n期望 %q", got, want)
	}
}

func TestFetchRSSEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<rss><channel><title>nothing</title></channel></rss>"))
	}))
	defer srv.Close()
	if _, err := fetchRSS(srv.Client(), NewsSource{"empty", srv.URL}); err == nil {
		t.Errorf("没有条目时应当报错，这样界面才会显示获取失败而不是空白")
	}
}

func TestLoadSources(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "news.txt")

	// 文件不存在：用默认来源
	if got := loadSources(path); !reflect.DeepEqual(got, defaultSources) {
		t.Errorf("没有配置文件时应返回默认来源，得到 %v", got)
	}

	// 带 BOM、注释、空行、无效行
	content := "\ufeff# 注释\n\n量子位 · AI=https://www.qbitai.com/feed\n没有等号的行\n=没有名字\nThe Verge AI = https://www.theverge.com/rss/ai-artificial-intelligence/index.xml\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []NewsSource{
		{Name: "量子位 · AI", URL: "https://www.qbitai.com/feed"},
		{Name: "The Verge AI", URL: "https://www.theverge.com/rss/ai-artificial-intelligence/index.xml"},
	}
	if got := loadSources(path); !reflect.DeepEqual(got, want) {
		t.Errorf("解析 news.txt 不对：\n得到 %+v\n期望 %+v", got, want)
	}

	// 全是注释：退回默认来源
	if err := os.WriteFile(path, []byte("# 全部注释\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadSources(path); !reflect.DeepEqual(got, defaultSources) {
		t.Errorf("只有注释时应返回默认来源，得到 %v", got)
	}
}

const sampleHTML = `<html><body>
<a class="group article-link" title="中国公安部原副部长被查 &#8220;猎狐&#8221;" href="/news/china/story20261206-1?ref=home-top-news" data-rd=""></a>
<a href="/news/china/story20261206-1?ref=other"><span>同一篇文章的重复链接</span></a>
<a class="x" href="/news/world/story20261207-2"><b>加粗标题</b>与普通文字足够长</a>
<a href="/news/china">频道导航链接不是文章</a>
<a href="/news/china/story20261207-3">太短</a>
</body></html>`

func TestFetchHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(sampleHTML))
	}))
	defer srv.Close()
	items, err := fetchNews(srv.Client(), NewsSource{"网页", "html:" + srv.URL + "/"})
	if err != nil {
		t.Fatalf("html: %v", err)
	}
	got := make([]string, len(items))
	for i, it := range items {
		got[i] = it.Title
	}
	want := []string{"中国公安部原副部长被查 “猎狐”", "加粗标题与普通文字足够长"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("网页抓取结果不对：\n得到 %q\n期望 %q", got, want)
	}
}

func TestLoadProxy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.txt")
	if got := loadProxy(path); got != "" {
		t.Errorf("没有 proxy.txt 时应返回空，得到 %q", got)
	}
	for _, c := range []struct {
		content string
		want    string
	}{
		{"# 说明\n\n# http://192.168.1.10:7890\n", ""},
		{"\ufeff192.168.1.10:7890\nhttp://other:1\n", "http://192.168.1.10:7890"},
		{"  https://proxy.example:8443  \n", "https://proxy.example:8443"},
		{"\n\n", ""},
	} {
		if err := os.WriteFile(path, []byte(c.content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := loadProxy(path); got != c.want {
			t.Errorf("内容 %q：得到 %q，期望 %q", c.content, got, c.want)
		}
	}
}

// TestCandidateFeeds 联网检查一批候选新闻来源，打印每个来源抓到几条和前几条标题，
// 用来挑选默认来源。默认跳过，设置 LIVEDASH_LIVE=1 才运行。
func TestCandidateFeeds(t *testing.T) {
	if os.Getenv("LIVEDASH_LIVE") == "" {
		t.Skip("设置 LIVEDASH_LIVE=1 才联网测试")
	}
	candidates := []NewsSource{
		{Name: "量子位", URL: "https://www.qbitai.com/feed"},
		{Name: "机器之心", URL: "https://www.jiqizhixin.com/rss"},
		{Name: "36氪", URL: "https://36kr.com/feed"},
		{Name: "IT之家", URL: "https://www.ithome.com/rss/"},
		{Name: "Solidot", URL: "https://www.solidot.org/index.rss"},
		{Name: "少数派", URL: "https://sspai.com/feed"},
		{Name: "The Verge AI", URL: "https://www.theverge.com/rss/ai-artificial-intelligence/index.xml"},
		{Name: "The Verge 科技", URL: "https://www.theverge.com/rss/tech/index.xml"},
		{Name: "TechCrunch AI", URL: "https://techcrunch.com/category/artificial-intelligence/feed/"},
		{Name: "Ars Technica", URL: "https://feeds.arstechnica.com/arstechnica/index"},
		{Name: "Hacker News AI", URL: "https://hnrss.org/newest?q=AI"},
		{Name: "联合早报", URL: "html:https://www.zaobao.com/"},
	}
	client := newClient()
	for _, src := range candidates {
		items, err := fetchNews(client, src)
		if err != nil {
			t.Logf("%-16s 失败: %v", src.Name, err)
			continue
		}
		t.Logf("%-16s %2d 条 | %s", src.Name, len(items), items[0].Title)
		for i, it := range items {
			if i >= 3 {
				break
			}
			t.Logf("                     %s", it.Title)
		}
	}
}

// TestLiveFeeds 真实联网抓一次默认来源。默认跳过，设置 LIVEDASH_LIVE=1 才运行。
func TestLiveFeeds(t *testing.T) {
	if os.Getenv("LIVEDASH_LIVE") == "" {
		t.Skip("设置 LIVEDASH_LIVE=1 才联网测试")
	}
	client := newClient()
	for _, src := range defaultSources {
		items, err := fetchNews(client, src)
		if err != nil {
			t.Errorf("%s: %v", src.Name, err)
			continue
		}
		t.Logf("%s: %d 条", src.Name, len(items))
		for i, it := range items {
			if i >= 4 {
				break
			}
			t.Logf("  %s", it.Title)
		}
		if len(items) < 5 {
			t.Errorf("%s: 只有 %d 条，少得可疑", src.Name, len(items))
		}
	}
}
