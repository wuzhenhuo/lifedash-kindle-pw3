// 手机编辑：看板在 Kindle 上开一个只给局域网用的网页，手机扫码打开就能增删改待办。
package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	phonePort = "8787"
	// 口令字符表：去掉了 0/O、1/I 这些容易看错的字符。
	tokenAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	tokenLength   = 10
)

// loadToken 读取手机编辑页的口令；第一次运行时生成，保存在 token.txt 里。
func loadToken(path string) string {
	if b, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")); validToken(t) {
			return t
		}
	}
	t := newToken()
	if err := os.WriteFile(path, []byte(t+"\n"), 0o644); err != nil {
		log.Printf("token: %v", err)
	}
	return t
}

func validToken(t string) bool {
	if len(t) != tokenLength {
		return false
	}
	for _, c := range t {
		if !strings.ContainsRune(tokenAlphabet, c) {
			return false
		}
	}
	return true
}

func newToken() string {
	buf := make([]byte, tokenLength)
	if _, err := rand.Read(buf); err != nil {
		// 极少走到这里：没有随机源时用时间凑一个，口令只用于局域网内防止误改。
		h := time.Now().UnixNano()
		for i := range buf {
			buf[i] = byte(h >> (uint(i) * 5))
		}
	}
	out := make([]byte, tokenLength)
	for i, v := range buf {
		out[i] = tokenAlphabet[int(v)%len(tokenAlphabet)]
	}
	return string(out)
}

// lanAddr 找到 Kindle 在无线网络里的 IPv4 地址，形如 192.168.1.20。没联网时返回空串。
func lanAddr() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

// phoneHub 把手机网页上的读写接到看板的数据上。get / set 都在看板主循环里执行。
type phoneHub struct {
	token string
	get   func() []Todo
	set   func([]Todo) error
}

type phoneSaveRequest struct {
	Todos []struct {
		Text string `json:"text"`
		Done bool   `json:"done"`
	} `json:"todos"`
}

// sanitize 限制来自手机的内容：去掉空行和首尾空白，每条最多 200 字，最多 200 条。
func sanitize(req phoneSaveRequest) []Todo {
	var out []Todo
	for _, t := range req.Todos {
		text := strings.Join(strings.Fields(t.Text), " ")
		r := []rune(text)
		if len(r) == 0 {
			continue
		}
		if len(r) > 200 {
			r = r[:200]
			text = string(r) + "…"
		}
		out = append(out, Todo{Text: text, Done: t.Done})
		if len(out) == 200 {
			break
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func (h *phoneHub) handler() http.Handler {
	mux := http.NewServeMux()
	base := "/" + h.token + "/"

	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		// 这个模式会匹配口令路径下面的所有 GET 请求，所以要把子路径的情况分开处理
		switch r.URL.Path {
		case base + "save":
			// 用浏览器直接打开了保存接口
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		case base:
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, phonePage)
	})
	mux.HandleFunc("GET "+base+"list", func(w http.ResponseWriter, r *http.Request) {
		if h.get == nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, map[string]any{"todos": h.get()})
	})
	mux.HandleFunc("POST "+base+"save", func(w http.ResponseWriter, r *http.Request) {
		if h.set == nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		var req phoneSaveRequest
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		if err == nil {
			err = json.Unmarshal(body, &req)
		}
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := h.set(sanitize(req)); err != nil {
			log.Printf("phone save: %v", err)
			http.Error(w, "save failed", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "count": len(sanitize(req))})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// 路径对但方法不对（比如用浏览器直接打开 save），明确拒绝
		if r.URL.Path == base+"save" || r.URL.Path == base+"list" {
			if r.URL.Path == base+"save" {
				w.Header().Set("Allow", "POST")
			} else {
				w.Header().Set("Allow", "GET")
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.NotFound(w, r)
	})
	return mux
}

// servePhone 启动手机编辑网页服务。正常情况下一直运行到程序退出，返回值总是非空的错误。
func servePhone(h *phoneHub) error {
	srv := &http.Server{
		Addr:              ":" + phonePort,
		Handler:           h.handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}
	log.Printf("phone editor listening on port %s", phonePort)
	err := srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return errors.New("服务被关闭")
	}
	return err
}

// phonePage 是手机上打开的编辑页。地址和接口都相对于带口令的路径，不需要再输口令。
const phonePage = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>生活看板 · 待办</title>
<style>
body{font-family:-apple-system,"PingFang SC","Microsoft YaHei",sans-serif;margin:0;padding:16px;background:#fff;color:#111}
h1{font-size:20px;margin:0 0 6px}
p.tip{color:#666;margin:0 0 10px;font-size:14px}
ul{list-style:none;margin:0;padding:0}
.row{display:flex;align-items:center;gap:10px;padding:8px 0;border-bottom:1px solid #eee}
.row input[type=checkbox]{width:26px;height:26px;flex:none}
.row input[type=text]{flex:1;font-size:18px;border:0;padding:8px 0;min-width:0}
.row button{flex:none;font-size:20px;border:0;background:none;padding:8px 10px;color:#888}
#add{display:flex;gap:10px;margin:14px 0}
#add input{flex:1;font-size:18px;border:1px solid #bbb;border-radius:8px;padding:10px;min-width:0}
#add button{font-size:18px;padding:10px 18px}
button{border:1px solid #111;background:#fff;border-radius:8px}
#save{width:100%;font-size:20px;padding:14px;background:#111;color:#fff;border-color:#111;margin-top:6px}
#msg{text-align:center;color:#555;min-height:24px;margin:10px 0 0}
.empty{color:#999;padding:16px 0}
</style>
</head>
<body>
<h1>生活看板 · 待办</h1>
<p class="tip">勾上表示已完成。改完点保存，看板会立刻更新。</p>
<ul id="list"></ul>
<div id="add"><input id="newText" type="text" placeholder="添加一条待办" autocomplete="off"><button id="addBtn">添加</button></div>
<button id="save">保存</button>
<div id="msg"></div>
<script>
function row(t){
  var li=document.createElement('li');li.className='row';
  var cb=document.createElement('input');cb.type='checkbox';cb.checked=!!t.done;
  var tx=document.createElement('input');tx.type='text';tx.value=t.text;tx.placeholder='待办内容';
  var del=document.createElement('button');del.textContent='✕';del.setAttribute('aria-label','删除');del.onclick=function(){li.remove();};
  li.append(cb,tx,del);return li;
}
function collect(){
  var out=[];
  document.querySelectorAll('#list .row').forEach(function(li){
    var text=li.querySelector('input[type=text]').value.trim();
    if(text){out.push({text:text,done:li.querySelector('input[type=checkbox]').checked});}
  });
  return out;
}
function show(list){
  var ul=document.getElementById('list');ul.innerHTML='';
  if(!list.length){var e=document.createElement('li');e.className='empty';e.textContent='还没有待办，在下面添加一条。';ul.appendChild(e);return;}
  list.forEach(function(t){ul.appendChild(row(t));});
}
function load(){
  return fetch('list').then(function(r){return r.json();}).then(function(d){show(d.todos||[]);});
}
document.getElementById('addBtn').onclick=function(){
  var i=document.getElementById('newText');
  var empty=document.querySelector('#list .empty');if(empty){empty.remove();}
  if(i.value.trim()){document.getElementById('list').appendChild(row({text:i.value.trim(),done:false}));i.value='';}
  i.focus();
};
document.getElementById('newText').addEventListener('keydown',function(e){if(e.key==='Enter'){document.getElementById('addBtn').click();e.preventDefault();}});
document.getElementById('save').onclick=function(){
  var m=document.getElementById('msg');m.textContent='正在保存…';
  fetch('save',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({todos:collect()})})
    .then(function(r){if(!r.ok){throw new Error('看板没有接受这次修改');}return r.json();})
    .then(function(){m.textContent='已保存';return load();})
    .catch(function(e){m.textContent='保存失败：'+e.message+'。确认手机和 Kindle 在同一个 Wi-Fi 下，且看板正在运行。';});
};
load().catch(function(){document.getElementById('msg').textContent='读取失败，请确认看板正在运行。';});
</script>
</body>
</html>`
