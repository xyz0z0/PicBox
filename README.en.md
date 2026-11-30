# PicBox

[简体中文](./README.md)

PicBox is a self-hosted image library and hosting service. Upload, organize, and share images from your browser. The server and web interface ship in a single Go binary, and PicBox stores its data locally.

## Features

- Upload files or import them from URLs. PicBox keeps the original JPEG, PNG, GIF, and WebP files, including animations, and generates thumbnails automatically.
- Filter by tag, manage images in bulk, and switch between gallery and table views. Copy links to share images or hide them from others.
- Recover deleted images from the trash or download your library as a ZIP file.
- Invite users with activation codes, manage accounts and quotas in the admin panel, and use API keys for scripting.

## Installation

### Linux server

The installer works on Linux with systemd on amd64 and arm64. It downloads and verifies the release package, then installs and starts the `picbox` service.

```sh
curl -fsSL -o picbox-install.sh https://raw.githubusercontent.com/HeyBigBob/PicBox/main/scripts/install.sh &&
  sudo bash picbox-install.sh
```

By default, the service listens on `127.0.0.1:3001` and stores data in `/var/lib/picbox`. For a remote server, run the following SSH command on your computer, replacing `user@server` with your login and server address.

```sh
ssh -N -L 3001:127.0.0.1:3001 user@server
```

Open <http://127.0.0.1:3001> and sign up. The first account becomes an administrator and can sign up without an activation code.

To use a domain name, set `BASEURL` in `/etc/picbox.env` to your public HTTPS URL, run `sudo systemctl restart picbox`, and configure a reverse proxy to forward requests to `127.0.0.1:3001`. For reverse proxy setup, manual installation, upgrades, and rollbacks, see the [deployment guide (Chinese)](./deploy/INSTALL.md). Download packages for manual installation from [GitHub Releases](https://github.com/HeyBigBob/PicBox/releases).

### Try it locally from source

You need Go 1.26 or later. The repository includes the built web interface, so you can build PicBox directly.

```sh
git clone https://github.com/HeyBigBob/PicBox.git
cd PicBox
CGO_ENABLED=0 go build -o dist/picbox ./cmd/picbox
./dist/picbox
```

Once it starts, open <http://127.0.0.1:3001>. By default, PicBox stores data in `data/` under the current directory.

PicBox is available under the [MIT License](./LICENSE).
