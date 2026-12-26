# Linux 本地构建与桌面能力

以下命令面向 Ubuntu 24.04 或提供 GTK 4、WebKitGTK 6 开发包的兼容系统，在仓库根目录执行。项目要求 Go 1.26、Node.js 22、pnpm 10 和 C 编译器。安装系统依赖：

```bash
sudo apt-get update
sudo apt-get install -y --no-install-recommends build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev
```

安装与项目 Go 模块版本一致的 Wails CLI，安装前端依赖并构建：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
export PATH="$(go env GOPATH)/bin:$PATH"
corepack enable
corepack prepare pnpm@10 --activate
pnpm -C frontend install --frozen-lockfile
wails3 task build
```

构建结果默认位于 `bin/omnikit`。任务还会生成绑定、图标及 desktop 文件，并调用 `go mod tidy`；请先检查工作区是否允许这些文件发生变化。不同 Linux 发行版的包名可能不同。以上为 Linux 本机构建路径，需在对应 Linux 桌面环境验证。

也可以在已构建前端资源的开发机上交叉编译 x86-64 可执行文件。当前工作台已在 Apple Silicon 上通过下列交叉编译。交叉编译不会验证目标机的动态库、桌面权限、通知或托盘。

```bash
cd "$(git rev-parse --show-toplevel)"
pnpm --dir frontend exec vite build --emptyOutDir false
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -tags production,purego -ldflags="-w -s" -o bin/workbench-dev/OmniKit-Linux-amd64 .
```

- 登录启动使用 `$XDG_CONFIG_HOME/autostart/io.github.daemonx666.omnikit.desktop`，未设置时使用 `~/.config/autostart`；关闭时保留文件并设置 `Hidden=true`。应用拒绝覆盖不带自身管理标记的同名文件。
- Wayland 文本剪贴板需要 `wl-copy`、`wl-paste`；X11 需要 `xclip`。启动时检测程序及会话环境；Wayland 不可用时可退回 X11。历史通过轮询文本变化实现，无法捕获轮询间被覆盖的短暂内容，也不支持图片和文件。带常见密码管理器类型标记的内容会被跳过；没有隐私标记的敏感文本无法识别，应关闭剪贴板历史或避免复制此类内容。
- 回收站使用 `gio trash`；没有 `gio` 或桌面回收站不支持时返回错误，不会永久删除作为后备。
- 容器、远程桌面、沙箱、不同桌面环境及托盘行为可能有所不同，需在目标环境验证；不能以源码实现推断已完成发行版联调。
