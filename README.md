# Cloudy 云音乐 · NAS 版

在 NAS 应用中心打开 Cloudy，用网易云音乐 App 扫码登录。电脑或手机浏览器负责绘制界面和播放声音，关闭网页会停止播放。搜索、歌单、播客、播放队列、逐字歌词、音效和播放页沿用 Cloudy 的 Go / MyGo 实现。浏览器首次打开会加载播放器程序，后续访问可以复用缓存。

同一台 NE200 的 Cloudy 服务只运行一份。使用同一浏览器入口重复打开时，新标签页会等待。关闭正在使用的标签页后，下一个标签页自动接手播放器。

手机和电脑共用这台 NAS 的一个网易云账号。在任一设备扫码后，其他设备通过 NAS 入口认证即可使用同一账号。Cloudy 把登录凭据保存在应用私有目录，重开浏览器或重启服务都可恢复。退出登录会让所有设备退出网易云。

## 下载和本地音乐

安装时选择应用中心的机械硬盘工作区。歌曲默认保存到该工作区的「音乐」文件夹。在「设置 → 下载与硬盘」可查看工作区、剩余空间，修改下载子目录、文件名、歌手／专辑分组和下载音质。在歌曲的更多菜单中选择「下载到机械硬盘」。网易云按当前账号和歌曲的下载权益返回文件；MP3 和 FLAC 可保存歌曲标签、封面及歌词。

「本地音乐」读取整个授权工作区，「下载歌曲」只列出当前下载目录中的音乐。你可以用 NAS 文件管理器放入自己的音乐，再点「重新扫描」。机械硬盘不可用时，仍能在线播放；设置会提示如何恢复下载。工作区供使用这套 NAS 应用的家庭成员共享。

使用支持 WebAssembly 和 WebGL 的现代浏览器。手机竖屏时，点左上角可展开导航，榜单和歌词随屏幕宽度排列，底部保留播放控制。横屏或调整窗口大小时，页面会自动重新布局。下载与登录需要 NAS 能访问网易云。

## 安装

在 [NAS App Relay 应用商店](https://github.com/JiyeHoo/nas-app-store) 点击「刷新商店」，打开「Cloudy 云音乐」，选择机械硬盘上的数据目录并点击「立即安装」。安装完成后，从「我的应用」打开 Cloudy。

NAS 无法直接下载时，先在电脑上打开 [v0.1.3 下载页](https://github.com/JiyeHoo/nas-cloudy/releases/tag/v0.1.3)。迅雷私有云 NE200 选 `linux-arm64`，Intel 或 AMD 的 64 位 NAS 选 `linux-amd64`。将安装包原样传到 NAS，在应用中心的「导入离线安装包」中选择 Cloudy 和对应架构，填写安装包在 NAS 上的绝对路径。校验通过后，回到应用卡片安装。

![Cloudy 推荐与榜单](store/apps/cloudy/screenshots/01-home.png)

## 构建

需要 Go 1.27.3 或更新版本、Python 3.11+ 和 patch。首次构建需要网络下载 go.sum 锁定的依赖。下面的步骤生成浏览器程序、两种架构的安装包、校验和及对应的商店清单。

```sh
python3 scripts/build-web.py
go test ./...
python3 scripts/release.py
```

独立预览可用下列命令。预览目录是专门用于本机验收的普通目录；商店启动参数只允许使用已授权的数据盘下载。

```sh
mkdir -p .preview/home .preview/workspace
go build -o .preview/cloudy .
.preview/cloudy --port 18346 --mount /openclaw/apps/cloudy \
  --home "$PWD/.preview/home" --workspace "$PWD/.preview/workspace" \
  --source "$PWD/dist/source.tar.gz" --preview-storage
```

打开 [本机预览](http://127.0.0.1:18346/openclaw/apps/cloudy/)。运行中的应用在「设置 → 关于 → 下载源码」提供对应版本的源代码与构建脚本。Cloudy 由 nya 维护，源自 egoist 的 mygo-cloudmusic；NAS 修改沿用 AGPLv3。上游提交和依赖许可证见 NOTICE。[Cloudy 项目](https://github.com/nya-owo/cloudy)
