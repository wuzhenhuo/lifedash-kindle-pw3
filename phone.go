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
<title>明日看板 · Tomorrow Dashboard</title>
<style>
:root{color-scheme:light;--ink:#172c23;--muted:#53655a;--line:#d3e0d7;--accent:#225943}
*{box-sizing:border-box}
body{margin:0;padding:clamp(18px,5vw,64px);background:#edf3ee;color:var(--ink);font:16px/1.5 system-ui,"PingFang SC","Microsoft YaHei",sans-serif}
main{max-width:650px;margin:auto}
header{padding:clamp(24px,6vw,44px);border-radius:24px 24px 0 0;background:#1c4434;color:#fff}
h1,h2,p{margin:0}
h1{font-size:clamp(32px,7vw,52px);line-height:1.2;letter-spacing:.06em}
h1 span{display:block;margin-top:8px;color:#d7eadc;font-size:17px;font-weight:500;letter-spacing:.04em}
section{padding:clamp(16px,5vw,36px);background:#fff;border:1px solid var(--line);border-top:0;border-radius:0 0 24px 24px;box-shadow:0 14px 32px #234c3710}
h2{font-size:22px}
h2 span{margin-left:.5em;color:var(--muted);font-size:15px;font-weight:500}
.tip,.empty,#msg{color:var(--muted);font-size:14px}
.tip{margin:6px 0 20px}
.tip span{display:block}
ul{list-style:none;margin:0;padding:0}
.row{display:flex;align-items:center;gap:10px;margin-bottom:8px;padding:5px 8px;background:#f4f7f4;border:1px solid var(--line);border-radius:12px}
input,button{font:inherit;color:inherit}
.row input[type=checkbox]{width:22px;height:22px;flex:none;accent-color:var(--accent)}
.row input[type=text]{flex:1;min-width:0;border:0;padding:10px 4px;background:transparent}
.row input:checked+input{color:var(--muted);text-decoration:line-through}
button{min-height:44px;border:1px solid var(--line);background:#fff;border-radius:10px;cursor:pointer;font-weight:600}
button:hover{background:#e8f0e9}
:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
.row button{width:44px;flex:none;border-color:transparent;background:transparent}
.row button:hover{background:#e8f0e9}
#add{display:flex;gap:8px;margin:16px 0 12px}
#add input{flex:1;min-width:0;padding:10px;border:1px solid var(--line);border-radius:10px}
#add button{flex:none;padding:0 12px}
#save{width:100%;background:var(--accent);color:#fff;border-color:var(--accent)}
#save:hover{background:#194633}
#msg{text-align:center;margin-top:10px}
#msg:empty{margin:0}
.empty{padding:18px 12px;border:1px dashed var(--line);border-radius:12px;text-align:center}
footer{padding:16px 0 0;text-align:center;color:var(--muted);font-size:14px}
footer a{color:var(--accent);text-underline-offset:3px}
</style>
</head>
<body>
<main>
<header><h1>明日看板 <span lang="en">Tomorrow Dashboard</span></h1></header>
<section aria-labelledby="todoTitle">
<h2 id="todoTitle">待办清单 <span lang="en">Todo List</span></h2>
<p class="tip">勾选完成的待办，保存后同步到 Kindle。<span lang="en">Check off completed tasks and save to sync with Kindle.</span></p>
<ul id="list"></ul>
<div id="add"><input id="newText" type="text" placeholder="新待办 / New task" aria-label="新待办 / New task" autocomplete="off"><button id="addBtn">添加 <span lang="en">Add</span></button></div>
<button id="save">保存 <span lang="en">Save</span></button>
<div id="msg" role="status"></div>
</section>
<footer><span lang="en">Designer WuZhen</span> · <a href="https://www.alexzhenwu.com">www.alexzhenwu.com</a></footer>
</main>
<script>
function row(t){
  var li=document.createElement('li');li.className='row';
  var cb=document.createElement('input');cb.type='checkbox';cb.checked=!!t.done;cb.setAttribute('aria-label','已完成 / Completed');
  var tx=document.createElement('input');tx.type='text';tx.value=t.text;tx.placeholder='待办内容 / Task';tx.setAttribute('aria-label','待办内容 / Task');
  var del=document.createElement('button');del.textContent='✕';del.setAttribute('aria-label','删除 / Delete');del.onclick=function(){li.remove();updateEmpty();};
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
function updateEmpty(){
  var ul=document.getElementById('list');
  var empty=ul.querySelector('.empty');
  if(ul.querySelector('.row')){
    if(empty){empty.remove();}
  }else if(!empty){
    empty=document.createElement('li');
    empty.className='empty';
    empty.textContent='还没有待办 / No tasks yet';
    ul.appendChild(empty);
  }
}
function show(list){
  var ul=document.getElementById('list');ul.innerHTML='';
  list.forEach(function(t){ul.appendChild(row(t));});
  updateEmpty();
}
function load(){
  return fetch('list').then(function(r){
    if(!r.ok){throw new Error('Load failed');}
    return r.json();
  }).then(function(d){show(d.todos||[]);});
}
document.getElementById('addBtn').onclick=function(){
  var i=document.getElementById('newText');
  if(i.value.trim()){
    document.getElementById('list').appendChild(row({text:i.value.trim(),done:false}));
    i.value='';
    updateEmpty();
  }
  i.focus();
};
document.getElementById('newText').addEventListener('keydown',function(e){if(e.key==='Enter'){document.getElementById('addBtn').click();e.preventDefault();}});
document.getElementById('save').onclick=function(){
  var m=document.getElementById('msg');m.textContent='正在保存… / Saving…';
  fetch('save',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({todos:collect()})})
    .then(function(r){if(!r.ok){throw new Error('看板没有接受这次修改');}return r.json();})
    .then(function(){m.textContent='已保存 / Saved';return load();})
    .catch(function(){m.textContent='保存或同步失败，请检查 Wi-Fi 和看板。 / Could not save or sync. Check Wi-Fi and the dashboard.';});
};
load().catch(function(){document.getElementById('msg').textContent='读取失败，请确认看板正在运行。 / Could not load tasks. Check that the dashboard is running.';});
</script>
</body>
</html>`
