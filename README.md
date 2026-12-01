# PicBox

[English](./README.en.md)

PicBox 是自托管的图片库和图床。用浏览器上传、整理和分享图片。服务和网页打包在一个 Go 二进制里，数据保存在本地。

## 功能

- 上传文件或通过 URL 导入，保留 JPEG、PNG、GIF 与 WebP 原图（含动画），自动生成缩略图。
- 按标签筛选和批量管理图片，在画廊视图与列表视图间切换，复制图片链接或隐藏图片。
- 从回收站找回误删图片，或把图库打包为 ZIP 下载。
- 通过激活码邀请用户，在管理后台设置配额、管理账号，使用 API Key 接入脚本。

## 安装

### Linux 服务器

适用于使用 systemd 的 Linux（amd64 / arm64）。脚本会下载并校验发布包，然后安装并启动 `picbox` 服务。

```sh
curl -fsSL -o picbox-install.sh https://raw.githubusercontent.com/HeyBigBob/PicBox/main/scripts/install.sh &&
  sudo bash picbox-install.sh
```

安装后，服务默认只监听 `127.0.0.1:3001`，数据存放在 `/var/lib/picbox`。如果安装在远程服务器，在自己的电脑上建立 SSH 转发（将 `user@server` 换成实际登录地址）。

```sh
ssh -N -L 3001:127.0.0.1:3001 user@server
```

然后打开 <http://127.0.0.1:3001> 注册。首个注册账号自动成为管理员，无需激活码。

通过域名访问时，在 `/etc/picbox.env` 中把 `BASEURL` 设为实际 HTTPS 地址，运行 `sudo systemctl restart picbox`，并让反向代理转发到 `127.0.0.1:3001`。反向代理配置、手动安装、升级与回滚步骤见 [部署指南](./deploy/INSTALL.md)。手动安装的压缩包可从 [GitHub Releases](https://github.com/HeyBigBob/PicBox/releases) 下载。

### 从源码本地试用

需要 Go 1.26 或更新版本。仓库已包含前端构建产物，可以直接构建。

```sh
git clone https://github.com/HeyBigBob/PicBox.git
cd PicBox
CGO_ENABLED=0 go build -o dist/picbox ./cmd/picbox
./dist/picbox
```

启动后打开 <http://127.0.0.1:3001>。本地数据默认存放在当前目录的 `data/`。

PicBox 使用 [MIT 许可证](./LICENSE)。
