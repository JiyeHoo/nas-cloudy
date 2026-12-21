<div align="center">

<img src="resources/icon.png" width="128" alt="Cloudy 图标">

# Cloudy

**原生、轻量的第三方网易云音乐桌面客户端**

[![最新版本](https://img.shields.io/github/v/release/nya-owo/cloudy?label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC&color=e0606a)](https://github.com/nya-owo/cloudy/releases/latest)
[![下载量](https://img.shields.io/github/downloads/nya-owo/cloudy/total?label=%E4%B8%8B%E8%BD%BD&color=e0606a)](https://github.com/nya-owo/cloudy/releases)
[![Stars](https://img.shields.io/github/stars/nya-owo/cloudy?label=Stars&color=e0606a)](https://github.com/nya-owo/cloudy/stargazers)
![平台](https://img.shields.io/badge/Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-555)
[![许可证](https://img.shields.io/badge/license-AGPL--3.0-555)](LICENSE)

[下载](#下载) · [界面一览](#界面一览) · [功能](#功能) · [构建](#构建) · [更新日志](CHANGELOG.md)

<img src="docs/media/demo-nowplaying.webp" width="860" alt="正在播放页：丝绸背景随封面变色，歌词逐字点亮">

<sub><a href="https://github.com/nya-owo/cloudy/raw/main/docs/media/demo.mp4">下载 24 秒演示视频</a>（无声，7.5 MB）</sub>

</div>

Cloudy 由 nya 维护，基于 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 修改（原名 Cloud-nya），用 Go 和 [MyGo](https://github.com/egoist/mygo) 编写。界面全部由应用自己绘制，不用 WebView，Windows 安装包约 28 MB。

本项目与网易云音乐官方无关，音乐版权归各权利人所有。

## 界面一览

### 封面的颜色，铺满整个播放页

播放页背景会从当前封面取色，换一首歌就换一种气氛。

<img src="docs/media/cover-colors.jpg" alt="六首歌的播放页，背景各自取自封面">

背景共有九种，静态、烟雾和丝绸跟着封面变色，其余默认用自己的配色，也可以打开「颜色跟随封面」。丝绸会被鼠标搅动，低音来时颜色微微起伏；波纹是夏日泳池，鼓点一响荡开一圈水纹。

<img src="docs/media/backdrops.jpg" alt="九种播放页背景">

### 首页是一本可以翻页的台历

每日推荐、风格推荐、私人雷达、私人 FM、听歌周报各占一页。把卡片往上拉，或点右侧的书签，纸页会朝你翻起。

<img src="docs/media/demo-calendar.webp" alt="首页台历翻页">

### 液态玻璃

播放栏、菜单、弹窗和设置都可以用玻璃材质，透明度和折射强度可调，也能按位置分别选液态玻璃或毛玻璃。

<img src="docs/media/demo-glass.webp" alt="列表从玻璃播放栏下滚过">

### 「律动」视图

有流光、云阶、倾诉三种歌词效果：云阶把一句错落地分行弹出，倾诉拆成几行大字，唱到的字逐渐放大。还能让每个字唱到时迸出火花。

<img src="docs/media/demo-flow.webp" alt="律动歌词">

### 听得见，也看得见

「分析」页实时显示立体声频谱、频谱瀑布、响度（LUFS）、峰值、速度（BPM）和调性。

<img src="docs/media/demo-analysis.webp" alt="歌曲分析页">

### 设置

每一行只有名称和一个控件，说明在鼠标停在名称上时才出现，左上角可以搜索。

<img src="docs/media/settings.jpg" alt="播放页设置：选择背景">

## 功能

<table>
<tr>
<td width="50%" valign="top">

**听歌**

- 逐字歌词，原文、意译、音译随时切换
- 桌面歌词：横排或竖排，五种样式，配色、字体可选，可锁定，全屏时也能显示
- 迷你窗口：置顶小窗，能切歌、拖进度、调音量
- 音效：原声、流行、摇滚、爵士、古典、电子等 9 种预设，10 段均衡器，8D / 360° 环绕，低音、声场、人声、混响可调
- 智能音效按曲风调音，情绪调音按歌曲情绪和歌词调音
- 音量均衡、无缝播放和淡入淡出
- 听歌识曲（Windows）：听电脑正在播放的声音认歌，从听到的位置接着放
- 支持标准到 Hi-Res、超清母带音质，边下边播

</td>
<td width="50%" valign="top">

**发现与管理**

- 风格漫游：语种、心情、场景、曲风可以叠加
- 私人 FM、心动模式、历史日推、听歌周报
- 云盘：上传、删除、读取你上传的歌词
- 下载：按歌手、专辑分文件夹，自定义文件名，写入标签、封面和歌词
- 本地音乐：MP3、FLAC、M4A、WAV、AIFF、WMA、DSD
- 私信、评论、歌曲百科
- 歌单、专辑、搜索结果里批量操作

</td>
</tr>
<tr>
<td valign="top">

**界面与动效**

- 面板从按钮里长出来，关闭时收回去
- 封面在卡片和详情页之间飞入飞出
- 深浅色切换时，新主题从按钮处以圆形扩散开
- 主题色自选，也可跟随系统或封面
- 侧栏可以排序、隐藏
- 省电模式，一键关掉玻璃、微光和动态背景

</td>
<td valign="top">

**好用的小事**

- 任务栏缩略图：封面和播放按钮（Windows）
- 全局快捷键，每一项都能自己录制
- 单实例，开机启动，托盘常驻
- 后台静默时回收内存
- 触屏（实验性，仅 Windows）
- 应用内更新，可选镜像源
- AI 控制：Claude Code、Codex 可通过 [cloudy-dev MCP](mcp/README.md) 操作 Cloudy

</td>
</tr>
</table>

<details>
<summary><b>继承自原项目的功能</b></summary>

- 扫码登录，登录态保存在系统凭据存储中
- 每日推荐、推荐歌单、排行榜、我的歌单
- 搜索单曲、歌手、专辑、歌单、用户与播客，输入时显示搜索建议
- 歌手页、专辑页与用户页
- 播客：浏览、收听、订阅；可在本机把节目转写成字幕（Qwen3-ASR）
- 退出后再打开，从上次的播放队列与进度继续
- 听过的歌曲缓存在本机，再次播放无需等待
- 浅色 / 深色 / 跟随系统

</details>

## 下载

到 [Releases](https://github.com/nya-owo/cloudy/releases/latest) 下载，安装包排在文件列表最前面。amd64 是 x64 / Intel，arm64 是 ARM64 / Apple 芯片。

| 系统 | 文件 | 状态 |
|---|---|---|
| Windows | `Cloudy-<版本>-<架构>-windows-setup.exe` | |
| macOS 13.0+ | `Cloudy-<版本>-<架构>-macos.dmg` | 实验性 |
| Linux | `Cloudy-<版本>-<架构>-linux.deb` | 实验性 |

<details>
<summary><b>Windows</b>：安装时提示「已保护你的电脑」怎么办</summary>

安装包没有代码签名，Windows 可能拦截。点「更多信息」，再选「仍要运行」。

</details>

<details>
<summary><b>macOS</b>：首次打开提示「已损坏」怎么办</summary>

下载对应架构的 `.dmg` 并拖入「应用程序」。安装包没有经过 Apple 签名和公证，首次打开若提示“已损坏，无法打开”，在终端执行一次：

```bash
xattr -cr /Applications/Cloudy.app
```

也可以用一行命令安装最新版，这样装的不会被拦：

```bash
curl -fsSL https://github.com/nya-owo/cloudy/releases/latest/download/install.sh | sh
```

未签名的 macOS 构建会把登录态保存在用户数据目录的私有文件（`0600`）中，避免自动更新后反复弹出钥匙串密码或丢失登录。

</details>

<details>
<summary><b>Linux</b>：安装方式与已知限制</summary>

推荐用上面同一行命令安装，装在 `~/.local` 里，不需要 root，之后能在软件里自动更新。Debian / Ubuntu 也可以用 `sudo apt install ./Cloudy-*-linux.deb` 安装 `.deb`，但这样装的版本不能自动更新。需要 GTK 3；声音走 PulseAudio / PipeWire，没有时用 ALSA。登录态存在系统钥匙串，没有钥匙串服务时改存私有文件。

还没有在真机上充分测试，以下功能暂不可用或受限：

- 桌面歌词锁定后鼠标不能穿透
- Wayland 下窗口位置记不住，全局快捷键要经系统授权
- 没有任务栏缩略图和缩略图按钮
- 不能选择音频输出设备
- 本地音乐文件夹不会自动刷新

反馈时请写上发行版和桌面环境（GNOME / KDE…，X11 还是 Wayland）。

</details>

遇到问题欢迎到 [Issues](https://github.com/nya-owo/cloudy/issues) 反馈。

## 构建

需要 Go 1.27+。

```bash
go tool mygo dev     # 开发模式运行
go tool mygo build   # 打包到 build/
go test -timeout 45m ./...  # 运行测试（internal/app 超过默认的 10 分钟）
go run ./scripts/testshard       # 只跑 internal/app，分 8 个进程同时跑
```

## 贡献者

<a href="https://github.com/nya-owo/cloudy/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=nya-owo/cloudy" alt="贡献者">
</a>

Cloudy 由 **nya-owo** 开发并维护，同时借助 AI 编程助手 **Claude**（Anthropic）和 **OpenAI Codex** 协助完成开发工作。感谢每一位提 PR、提 Issue 的朋友。

## 致谢

- [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)：本项目修改自它，原作者 egoist
- [MyGo](https://github.com/egoist/mygo)：原生 UI 与应用框架
- [Lucide](https://lucide.dev)：部分图标（ISC 许可）
- [NeteaseCloudMusicApi](https://github.com/Binaryify/NeteaseCloudMusicApi)：eapi 加密与登录流程的参考
- [folia-major](https://github.com/chthollyphile/folia-major)：歌词动画效果的参考
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx)、[Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) 与 [Silero VAD](https://github.com/snakers4/silero-vad)：本机语音识别

## 许可证

[AGPL-3.0](LICENSE)
