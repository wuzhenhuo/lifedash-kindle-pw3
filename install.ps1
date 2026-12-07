#Requires -Version 5.1
<#
  install.ps1 —— 构建「明日看板 / Tomorrow Dashboard」并装到已连接的 Kindle（Paperwhite 3）

  前提：
    1. Kindle 已越狱（设备上有 documents\JAILBROKEN.txt），固件 5.16.2.1.1；
    2. 电脑上装了 Go 1.22 或更新的版本；
    3. fonts\ 里有 SourceHanSansCN-Regular.otf 和 SourceHanSansCN-Bold.otf（思源黑体，下载方式见 README）；
    4. Kindle 用数据线连着电脑，「此电脑」里能看到 Kindle 盘符。

  用法：
    powershell -ExecutionPolicy Bypass -File .\install.ps1
    powershell -ExecutionPolicy Bypass -File .\install.ps1 -KindleRoot G:\
    （在中国大陆，如果下载依赖很慢，先执行：$env:GOPROXY = "https://goproxy.cn,direct"）

  它会构建两个版本（电脑版只用来生成首页图标，Kindle 版是真正运行的程序），然后写入：
    <Kindle>\lifedash\lifedash          Kindle 版二进制
    <Kindle>\lifedash\fonts\*.otf       字体
    <Kindle>\lifedash\start.sh          启动脚本
    <Kindle>\lifedash\todos.txt         待办清单（已存在则不覆盖）
    <Kindle>\lifedash\news.txt          新闻来源（只在你没改过时才更新）
    <Kindle>\lifedash\proxy.txt         代理设置（可选）
    <Kindle>\documents\LifeDashboard.sh       首页入口「明日看板 / Tomorrow Dashboard」
    <Kindle>\documents\LifeDashboard-Test.sh  首页入口「明日看板 / Tomorrow Dashboard (测试 90 秒 / 90s Test)」
#>

param(
    [string]$KindleRoot = "",
    [switch]$NoPause
)

$ErrorActionPreference = 'Stop'
$src = $PSScriptRoot

function Pause-Exit($code) {
    if (-not $NoPause) { Write-Host ''; Read-Host '按回车退出' | Out-Null }
    exit $code
}

# 写成 Linux 能直接执行的文本：UTF-8 无 BOM、LF 换行。
function Write-LinuxText($path, $text) {
    $t = $text -replace "`r`n", "`n"
    [System.IO.File]::WriteAllBytes($path, [System.Text.UTF8Encoding]::new($false).GetBytes($t))
}

# ---- 构建：电脑版（只用来生成首页图标）和 Kindle 版（ARM 软浮点静态二进制）----
$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) {
    Write-Host '没有安装 Go。请先安装 Go 1.22 或更新的版本：https://go.dev/dl/' -ForegroundColor Red
    Pause-Exit 1
}
$savedEnv = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; GOARM = $env:GOARM; CGO_ENABLED = $env:CGO_ENABLED }
$prevEAP = $ErrorActionPreference
$ErrorActionPreference = 'Continue'
Push-Location $src
try {
    Write-Host '=== 构建 ===' -ForegroundColor Cyan
    $env:CGO_ENABLED = '0'
    & $go.Source build -o lifedash.exe . 2>&1 | ForEach-Object { "  $_" }
    if ($LASTEXITCODE -ne 0) { Write-Host '电脑版构建失败' -ForegroundColor Red; Pop-Location; Pause-Exit 1 }
    $env:GOOS = 'linux'
    $env:GOARCH = 'arm'
    $env:GOARM = '5'
    & $go.Source build -trimpath -ldflags '-s -w' -o lifedash-arm . 2>&1 | ForEach-Object { "  $_" }
    if ($LASTEXITCODE -ne 0) { Write-Host 'Kindle 版构建失败' -ForegroundColor Red; Pop-Location; Pause-Exit 1 }
    Write-Host ("  Kindle 版：{0:N2} MB" -f ((Get-Item (Join-Path $src 'lifedash-arm')).Length / 1MB))
} finally {
    Pop-Location
    $ErrorActionPreference = $prevEAP
    foreach ($k in $savedEnv.Keys) {
        if ([string]::IsNullOrEmpty($savedEnv[$k])) { Remove-Item "Env:$k" -ErrorAction SilentlyContinue }
        else { Set-Item "Env:$k" -Value $savedEnv[$k] -ErrorAction SilentlyContinue }
    }
}

Write-Host '=== 安装 明日看板 到 Kindle ===' -ForegroundColor Cyan

foreach ($f in @('lifedash-arm', 'start.sh', 'fonts\SourceHanSansCN-Regular.otf', 'fonts\SourceHanSansCN-Bold.otf')) {
    if (-not (Test-Path (Join-Path $src $f))) {
        Write-Host "缺少文件：$src\$f（先在 lifedash 目录里构建）" -ForegroundColor Red
        Pause-Exit 1
    }
}

$roots = @()
if ($KindleRoot) {
    $roots += (Resolve-Path $KindleRoot).Path
} else {
    foreach ($d in [System.IO.DriveInfo]::GetDrives()) {
        if (-not $d.IsReady) { continue }
        $r = $d.RootDirectory.FullName
        if ($r -like 'C:\') { continue }
        if ((Test-Path (Join-Path $r 'system')) -and (Test-Path (Join-Path $r 'documents'))) { $roots += $r }
    }
}
if ($roots.Count -eq 0) {
    Write-Host '未找到 Kindle，请用数据线连接并解锁。' -ForegroundColor Red
    Pause-Exit 1
}

# 首页入口的图标：仓库里附带一份预生成的 assets\icon.png；
# 如果本机有字体文件并构建出了 lifedash.exe，就用它重新生成一份（字体没有也能装）。
$iconPng = Join-Path $src 'assets\icon.png'
$exe = Join-Path $src 'lifedash.exe'
if ((Test-Path $exe) -and (Test-Path (Join-Path $src 'fonts\SourceHanSansCN-Regular.otf'))) {
    $regen = Join-Path $src '.tmp-icon.png'
    $prev = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    & $exe -icon $regen *> $null
    $ErrorActionPreference = $prev
    if (Test-Path -LiteralPath $regen) { $iconPng = $regen }
}
if (-not (Test-Path -LiteralPath $iconPng)) {
    Write-Host '找不到图标文件 assets\icon.png' -ForegroundColor Red
    Pause-Exit 1
}
$iconB64 = [Convert]::ToBase64String([System.IO.File]::ReadAllBytes($iconPng))

function New-Scriptlet($name, $args) {
    $tail = if ($args) { "sh /mnt/us/lifedash/start.sh $args" } else { 'sh /mnt/us/lifedash/start.sh' }
    return @"
#!/bin/sh
# Name: $name
# Author: lifedash
# Icon: data:image/png;base64,$iconB64
# DontUseFBInk
if command -v setsid >/dev/null 2>&1; then
    nohup setsid $tail >/dev/null 2>&1 &
else
    nohup $tail >/dev/null 2>&1 &
fi
"@
}

foreach ($root in $roots) {
    Write-Host ''
    Write-Host "Kindle: $root" -ForegroundColor Green
    $fw = (Get-Content (Join-Path $root 'system\version.txt') -Raw -ErrorAction SilentlyContinue)
    if ($fw) { Write-Host ("  固件：{0}" -f $fw.Trim()) }
    if (-not (Test-Path (Join-Path $root 'documents\JAILBROKEN.txt'))) {
        Write-Host '  设备没有越狱标记（JAILBROKEN.txt），看板无法接管屏幕。' -ForegroundColor Yellow
        continue
    }

    $dst = Join-Path $root 'lifedash'
    New-Item -ItemType Directory -Force -Path $dst, (Join-Path $dst 'fonts') | Out-Null

    Copy-Item (Join-Path $src 'lifedash-arm') (Join-Path $dst 'lifedash') -Force
    Copy-Item (Join-Path $src 'fonts\*.otf') (Join-Path $dst 'fonts') -Force
    Write-LinuxText (Join-Path $dst 'start.sh') ([System.IO.File]::ReadAllText((Join-Path $src 'start.sh'), [System.Text.Encoding]::UTF8))

    $todoPath = Join-Path $dst 'todos.txt'
    if (-not (Test-Path $todoPath)) {
        Write-LinuxText $todoPath @"
# 明日看板待办：一行一条，[ ] 未完成，[x] 已完成。用电脑保存后拔线即可生效。
- [ ] 试试点方框完成一条待办
"@
        Write-Host '  已创建默认 todos.txt' -ForegroundColor Green
    } else {
        Write-Host '  todos.txt 已存在，未覆盖' -ForegroundColor Yellow
    }

    # ---- news.txt ----
    # 设备上的 news.txt 如果生效行全都在我随安装包发过的行里，就当作用户没改过，可以直接换成新的默认组合；
    # 只要有一行是用户自己加的，就不动它。
    $shippedLines = @(
        '联合早报=html:https://www.zaobao.com/',
        '量子位 · AI=https://www.qbitai.com/feed',
        'The Verge AI=https://www.theverge.com/rss/ai-artificial-intelligence/index.xml',
        'IT之家=https://www.ithome.com/rss/',
        'TechCrunch AI=https://techcrunch.com/category/artificial-intelligence/feed/',
        'Hacker News AI=https://hnrss.org/newest?q=AI'
    )
    $newsPath = Join-Path $dst 'news.txt'
    $needNews = -not (Test-Path $newsPath)
    $activeBefore = @()
    if (-not $needNews) {
        $activeBefore = @([System.IO.File]::ReadAllLines($newsPath, [System.Text.Encoding]::UTF8) |
            ForEach-Object { $_.Trim() } |
            Where-Object { $_ -ne '' -and -not $_.StartsWith('#') })
        $own = @($activeBefore | Where-Object { $shippedLines -notcontains $_ })
        if ($own.Count -eq 0) { $needNews = $true }
    }
    if ($needNews) {
        Write-LinuxText $newsPath @'
# 新闻来源：每行一个，写成 名称=地址。以 # 开头的行不生效。
# 地址是 RSS/Atom 订阅；写成 html:网页地址 表示从网页上的文章链接抓标题。
# 改完保存、拔线，重新进入看板后生效。屏幕上点「新闻」那一行即可在来源之间切换。
量子位 · AI=https://www.qbitai.com/feed
IT之家=https://www.ithome.com/rss/
TechCrunch AI=https://techcrunch.com/category/artificial-intelligence/feed/
The Verge AI=https://www.theverge.com/rss/ai-artificial-intelligence/index.xml

# 其它 AI 与科技来源，想用哪个就去掉行首的 #：
# Hacker News AI 的服务器从国内时通时不通，偶尔会抓不到。
# Hacker News AI=https://hnrss.org/newest?q=AI
# The Verge 科技=https://www.theverge.com/rss/tech/index.xml
# Ars Technica=https://feeds.arstechnica.com/arstechnica/index
# Solidot=https://www.solidot.org/index.rss
# 少数派=https://sspai.com/feed
# 联合早报=html:https://www.zaobao.com/

# BBC 和纽约时报在当前网络下打不开：域名被解析到了错误的地址，换用正确地址也连不上。
# 要用它们，Kindle 所在的网络必须能走代理：
#   1) 在 lifedash\proxy.txt 里写一行代理地址，例如 http://192.168.1.10:7890
#   2) 去掉下面行首的 #
# BBC 科技=https://feeds.bbci.co.uk/news/technology/rss.xml
# 纽约时报=https://rss.nytimes.com/services/xml/rss/nyt/HomePage.xml
'@
        Write-Host '  已写入默认 news.txt（AI 与科技）' -ForegroundColor Green
    } else {
        Write-Host '  news.txt 里有你自己加的来源，未覆盖。想换成 AI 与科技的默认组合，删掉这个文件后重新运行。' -ForegroundColor Yellow
        $activeBefore | ForEach-Object { Write-Host "      $_" }
    }
    $proxyPath = Join-Path $dst 'proxy.txt'
    if (-not (Test-Path $proxyPath)) {
        Write-LinuxText $proxyPath @'
# 代理地址，写一行即可。电脑上的代理软件需要开启「允许局域网连接」，地址填电脑的局域网 IP。
# 用的时候去掉下一行行首的 # 并改成你的地址；不需要代理就保持原样。
# http://192.168.1.10:7890
'@
    }

    Write-LinuxText (Join-Path $root 'documents\LifeDashboard.sh') (New-Scriptlet '明日看板 / Tomorrow Dashboard' '')
    Write-LinuxText (Join-Path $root 'documents\LifeDashboard-Test.sh') (New-Scriptlet '明日看板 / Tomorrow Dashboard (测试 90 秒 / 90s Test)' '-test-seconds 90')

    # 校验
    $a = (Get-FileHash (Join-Path $src 'lifedash-arm') -Algorithm SHA256).Hash
    $b = (Get-FileHash (Join-Path $dst 'lifedash') -Algorithm SHA256).Hash
    Write-Host ("  二进制：{0:N2} MB  哈希一致：{1}" -f ((Get-Item (Join-Path $dst 'lifedash')).Length / 1MB), ($a -eq $b)) -ForegroundColor Green

    $bin = [System.IO.File]::ReadAllBytes((Join-Path $dst 'lifedash'))
    $flags = '{0:X2}{1:X2}{2:X2}{3:X2}' -f $bin[39], $bin[38], $bin[37], $bin[36]
    Write-Host "  ELF e_machine=$('{0:X2}{1:X2}' -f $bin[19], $bin[18]) (0028=ARM)  e_flags=0x$flags (05000002=软浮点 EABI5)"
    if ($flags -ne '05000002') { Write-Host '  警告：不是预期的软浮点 ARM 二进制' -ForegroundColor Red }

    foreach ($f in @('start.sh', '..\documents\LifeDashboard.sh', '..\documents\LifeDashboard-Test.sh')) {
        $p = [System.IO.Path]::GetFullPath((Join-Path $dst $f))
        $bytes = [System.IO.File]::ReadAllBytes($p)
        $crlf = 0; $bom = $false
        for ($i = 0; $i -lt $bytes.Length - 1; $i++) { if ($bytes[$i] -eq 13 -and $bytes[$i + 1] -eq 10) { $crlf++ } }
        if ($bytes.Length -ge 3 -and $bytes[0] -eq 0xEF -and $bytes[1] -eq 0xBB -and $bytes[2] -eq 0xBF) { $bom = $true }
        $ok = ($crlf -eq 0) -and (-not $bom)
        Write-Host ("  {0,-34} {1:N0} 字节  LF/无BOM：{2}" -f (Split-Path $p -Leaf), $bytes.Length, $ok)
        if (-not $ok) { Write-Host '    警告：换行或编码不对，设备上会执行失败' -ForegroundColor Red }
    }

    $total = (Get-ChildItem $dst -Recurse -File | Measure-Object Length -Sum).Sum
    Write-Host ("  占用空间：{0:N1} MB   设备剩余：{1:N2} GB" -f ($total / 1MB), ([System.IO.DriveInfo]::new($root).AvailableFreeSpace / 1GB))
}

Write-Host ''
Write-Host '下一步：' -ForegroundColor Cyan
Write-Host '  1) 安全弹出、拔线；'
Write-Host '  2) 重启 Kindle（让书库重新索引出「明日看板 / Tomorrow Dashboard」入口）；'
Write-Host '  3) 先点「明日看板 / Tomorrow Dashboard (测试 90 秒 / 90s Test)」验证能显示、能点「退出」回到书库；'
Write-Host '  4) 没问题后再用「明日看板 / Tomorrow Dashboard」。'
Write-Host ''
Write-Host '待办：在电脑上编辑 <Kindle>\lifedash\todos.txt，保存后拔线即可。'

Pause-Exit 0
