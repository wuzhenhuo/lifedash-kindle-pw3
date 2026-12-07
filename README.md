# 明日看板 / Tomorrow Dashboard

Kindle Paperwhite 3 移植版 / Kindle Paperwhite 3 edition

Designer WuZhen · [www.alexzhenwu.com](https://www.alexzhenwu.com)

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

把越狱后的 Kindle Paperwhite 3 变成桌面墨水屏看板：时钟、农历、节气、北京天气与七天预报、待办、新闻。
程序在 Kindle 本机运行，不依赖电脑、不需要 Python。

原型参考 [davidhampgonsalves/Life-Dashboard](https://github.com/davidhampgonsalves/Life-Dashboard) 的思路，
但代码是为本设备重写的：原版是「电脑跑 Go 服务器 + Kindle 只负责 curl 图片」，数据源也全是作者私人的。

> 已在 Kindle Paperwhite 3（固件 5.16.2.1.1，越狱后）真机验证。其它机型需要按
> `render.go` 里的分辨率和 `dev_linux.go` 里的触摸、电量路径自行调整。

## 快速开始

1. Kindle 越狱（方法见 [KindleModding](https://kindlemodding.org/)）；
2. 克隆本仓库，准备两份字体文件（见下面「字体」）；
3. Kindle 插上电脑，运行 `install.ps1`；
4. 拔线、重启 Kindle，点书库里的「明日看板 / Tomorrow Dashboard」。

详细的安装步骤、屏幕操作、待办与新闻来源配置、故障排查都在本 README 后面的章节里。

## 字体

程序用 [思源黑体（Source Han Sans）](https://github.com/adobe-fonts/source-han-sans)渲染中文，
因许可证之外的分发体积原因，仓库里不带字体文件。下载后放到 `fonts\` 下：

```
fonts\SourceHanSansCN-Regular.otf
fonts\SourceHanSansCN-Bold.otf
```

有了字体，`install.ps1` 会同时构建电脑版（生成首页图标）和 Kindle 版；
没有字体时，安装也能完成，首页图标会使用仓库里附带的一份预生成图片。

## 屏幕上有什么

| 区域 | 内容 |
|---|---|
| 左上 | 公历日期、星期；下面一行大字是**农历**（如「十月十八」），后面跟当天的节气和节日（如「今日大雪」「春节」） |
| 右上 | 时钟；下面是电量 |
| 天气 | 北京当前气温、天气、体感/湿度/风速，以及七天预报；每一天下面标了农历日（初一显示月份） |
| 待办清单 / Todo List | 未完成的在前，已完成的在后；点方框切换；右上角「手机编辑」按钮打开二维码页 |
| 新闻 | 点标题那一行在几个来源之间切换 |
| 页脚 | 「刷新」「退出」；中间是最近更新时间 |

## 设备上的文件

| 路径 | 作用 |
|---|---|
| `/mnt/us/lifedash/lifedash` | ARM 静态二进制（Go 交叉编译，GOARM=5 软浮点） |
| `/mnt/us/lifedash/fonts/*.otf` | 思源黑体（开源） |
| `/mnt/us/lifedash/start.sh` | 启动脚本：停亚马逊界面 → 跑看板 → 退出时恢复界面 |
| `/mnt/us/lifedash/todos.txt` | 待办清单 |
| `/mnt/us/lifedash/news.txt` | 新闻来源，一行一个 `名称=地址`，`#` 开头的行不生效 |
| `/mnt/us/lifedash/proxy.txt` | 代理地址（可选），见下面「BBC 和纽约时报」 |
| `/mnt/us/lifedash/token.txt` | 手机编辑网页的口令（首次运行自动生成） |
| `/mnt/us/lifedash/lifedash.log` | 运行日志，排查问题看它 |
| `/mnt/us/documents/LifeDashboard.sh` | 首页入口「明日看板 / Tomorrow Dashboard」 |
| `/mnt/us/documents/LifeDashboard-Test.sh` | 首页入口「明日看板 / Tomorrow Dashboard (测试 90 秒 / 90s Test)」，跑 90 秒自动退出 |

## 怎么用

1. 电脑安全弹出、拔线，重启 Kindle（书库要重新索引才能看到新入口）。
2. 先点 **明日看板 / Tomorrow Dashboard (测试 90 秒 / 90s Test)**：确认能显示、点「退出」能回到书库。
3. 没问题后用 **明日看板 / Tomorrow Dashboard**。

待办格式（`todos.txt`，UTF-8，一行一条）：

```
- [ ] 未完成的事
- [x] 已完成的事
```

**插着 USB 线会怎样**：看板运行期间插上电脑只会充电，屏幕照常显示；点「退出」后如果线还插着，Kindle 才进入 U 盘模式，这时可以改 `todos.txt` / `news.txt`，改完弹出，回到书库再重新进看板。

## 手机编辑待办

看板页的待办区右上角有「手机编辑」按钮，点开是一个二维码页面：

1. 手机连上和 Kindle 相同的 Wi-Fi；
2. 扫码（扫不了就手动输入页面下方显示的地址和口令）；
3. 网页上增删改待办，点保存，Kindle 的屏幕立刻更新。

口令保存在 `token.txt`，首次运行自动生成，10 位大写字母数字（去掉了容易看错的 0/O、1/I）。网页只在局域网内可访问，且路径里必须带这个口令。

## 数据来源

| 内容 | 来源 | 说明 |
|---|---|---|
| 天气 | Open-Meteo（api.open-meteo.com） | 免密钥；北京 39.9042, 116.4074 |
| 新闻 1 | 量子位 `qbitai.com/feed` | 中文 AI 新闻 |
| 新闻 2 | IT之家 `ithome.com/rss/` | 中文科技新闻 |
| 新闻 3 | TechCrunch AI `techcrunch.com` | 英文 AI 新闻 |
| 新闻 4 | The Verge AI `theverge.com/rss/ai-artificial-intelligence` | 英文 AI 新闻 |
| 农历、节日 | 程序内置查表（1900–2100） | 离线可用 |
| 节气 | 按太阳黄经计算 | 离线可用，精度在半小时以内，日期可靠 |

新闻来源可以改：地址是 RSS/Atom 订阅；写成 `html:网页地址` 就从网页上路径带 `/story` 的链接里抓标题。`news.txt` 里备了几条可用的其它来源（Ars Technica、Solidot、少数派、联合早报）。

### BBC 和纽约时报

这两个在当前网络下直连不通。2026-12-07 实测：`feeds.bbci.co.uk`、`rss.nytimes.com`、`www.nytimes.com` 被解析到了 Meta 的网段（`2a03:2880:…`）；换成查到的真实地址后连接仍然超时。电脑和同一网络下的 Kindle 都一样，所以没法做成「填上地址就能用」。

要让它们工作，Kindle 所在的网络必须能走代理：

1. 电脑上的代理软件开启「允许局域网连接」；
2. 在 `lifedash\proxy.txt` 里写一行地址，例如 `http://192.168.1.10:7890`（IP 填电脑的局域网地址）；
3. 去掉 `news.txt` 里 BBC / 纽约时报那几行行首的 `#`。

写了代理后，天气和全部新闻都会走代理。

天气每 30 分钟、新闻每 60 分钟自动更新；断网时显示提示并继续重试。

## 出问题怎么办

| 现象 | 处理 |
|---|---|
| 首页看不到「明日看板 / Tomorrow Dashboard」 | 重启 Kindle；仍没有就确认 `documents\LifeDashboard.sh` 在 |
| 点了没反应 / 黑屏 | 长按电源键约 40 秒强制重启。入口不会开机自启，重启后回到正常书库 |
| 屏幕显示但点不动 | 触摸没读到，程序 10 分钟后自动退出；看 `lifedash.log` 里的 `touch device` 一行 |
| 某个新闻来源显示「暂时拿不到」 | 换一个来源，或按上面配置代理 |
| 手机打不开编辑页 | 确认手机和 Kindle 在同一 Wi-Fi、看板正在运行；口令见 `token.txt` |
| 退出后停在黑屏 | 强制重启 |

## 重新构建

```powershell
cd lifedash
$env:GOPROXY = "https://goproxy.cn,direct"      # 默认代理在当前网络不可达
go vet ./... ; go test ./...
$env:LIVEDASH_LIVE = "1"; go test -run LiveFeeds -v .   # 真实联网抓一次默认新闻来源
go build -o lifedash.exe .                      # 电脑版：生成首页图标
$env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="5"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags "-s -w" -o lifedash-arm .
```

预览：`.\lifedash.exe -preview out.png`（加 `-live` 拉真实天气和新闻，加 `-page phone` 渲染手机编辑页）。部署：运行仓库里的 `install.ps1`。

## 已验证与未验证

**真机已验证**（2026-12-07 00:26 起的设备日志，连续运行 9 小时以上，对应第一版程序）：

- 触摸设备 `/dev/input/event1`，坐标范围 x 0..1071、y 0..1447，与屏幕一一对应
- 点「退出」（约 911,1365）→ 程序结束 → `framework restarted`，回到书库
- 天气、新闻自动刷新按预期间隔持续成功；每屏绘制 0.7–1.3 秒
- `init=upstart`，使用 `/mnt/us/libkh/bin/fbink` 显示

**电脑侧已验证、真机未确认**（2026-12-07 09:45 与 14:55 更新）：

- 农历大字、节气标签、七天预报里的农历日：按真实数据渲染预览，逐带检查了墨迹位置，没有重叠或溢出
- 节气：2024–2027 年立春、春分、清明、夏至、秋分、冬至、大雪共 21 个日期全部与历书一致；2020–2040 年每年节气齐全、间隔 14–17 天
- 新闻：默认四个来源真实联网各抓到 10–20 条；RSS/Atom/网页抓取各有离线单元测试
- 手机编辑：HTTP 接口（列表/保存/坏请求/错误口令/错误方法）有端到端测试；二维码页面用 zxing-cpp 实扫识别成功，缩到 35% 加模糊加 JPEG 压缩后仍能识别；Kindle 端保存后落盘 `todos.txt`、屏幕自动重画已在电脑试运行确认
- 运行期间冻结 volumd（插电脑只充电）：照搬 KOReader 的做法
- 代理：`proxy.txt` 的解析有单元测试，没有真实代理可供端到端测试

**其它**：`go vet` 在 windows/amd64 与 linux/arm 均通过；农历换算对照 2010–2033 年春节、中秋、闰月等 20 多个锚点全部正确；ARM 二进制 ELF 头为 `e_machine=0x28`、`e_flags=0x05000002`（软浮点 EABI5）；脚本均为 LF 换行、无 BOM。
