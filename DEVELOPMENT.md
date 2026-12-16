# Remote Shell Desktop 开发与验收

源码：capkten/remote-shell-mcp；分支 `feat/management-console`；上游基线 `e2e35f6`。
本地构建版本 `0.2.0-local`，未提交、推送或发布。

## macOS（Apple Silicon）

在 Apple Silicon Mac 上使用原生终端、Xcode Command Line Tools、Go（版本见 go.mod）和 Node.js 22，运行：

```sh
./scripts/build-macos.sh
./scripts/smoke-macos.sh
```

脚本运行 Go 测试和 vet，构建两个 ARM64 程序，再用 desktop/package.json 指定的 Electron 打包。首次下载需要访问 GitHub Releases，已有官方压缩包可设置 `ELECTRON_ZIP` 为其绝对路径。升级 Electron 时，从对应版本的官方 SHASUMS256.txt 同步 darwin-arm64.zip 的一行到 `desktop/electron-macos.sha256`。

在 `dist/desktop` 中运行 `shasum -a 256 -c macos-checksums.txt` 可校验 ZIP。冒烟测试会在临时目录解压、验证本地签名和架构，启动桌面和后台，检查 MCP 路径与版本并退出。GitHub Actions 的 **macOS Apple Silicon desktop** 任务将 ZIP 和校验文件作为 `remote-shell-macos-arm64` 构件上传。

解压后将 Remote Shell.app 移入“应用程序”。当前运行时要求 macOS 13 或更高版本。构建使用 ad hoc 签名，未做 Apple 公证。数据和 MCP 程序默认保存在 `~/Library/Application Support/RemoteShellDesktop` 下。支持 SSH 私钥、SSH Agent 和临时密码，不能加密保存密码。关闭窗口后可通过 Dock 或菜单栏重新打开。

## Windows 使用

运行 `dist/desktop/Remote-Shell-0.2.0-Windows-x64.exe`，无需安装 Node 或 Go。
也可运行 `dist/desktop/win-unpacked/Remote Shell.exe`。首次启动添加服务器，再添加工作区。

- 服务器使用私钥路径或 SSH Agent。Windows OpenSSH Agent 通过命名管道连接；加密私钥建议加载到 Agent。
- 工作区绑定服务器、可选 Docker 容器及 Linux 绝对目录；默认 Shell 可选 sh / bash。
- 点击“新建 Shell”填写用途和所有者；终端支持交互、Ctrl+C、尺寸调整。
- 点击“运行任务”获得独立执行、实际退出码和持久日志。任务不继承另一个 Shell 的环境。
- “MCP 接入”生成当前应用的 stdio 配置；自行添加到 DSH、Codex 或其他 MCP 客户端。
- 关闭窗口隐藏到托盘，连接继续保留；托盘菜单退出会确认并关闭后台。
- MCP 客户端可按需启动同一后台，应用随后复用它。没有配置操作系统开机自启。

## 新增 MCP 接口

`workspace_list`：已保存工作区、实际连接、Shell / 任务状态。
`workspace_connect/disconnect/containers`：id 为服务器标识。
`workspace_open/run`：id 为工作区标识，owner 必填；run 需要 command；open 可提供 title。
`workspace_read/write/resize/close`：id 为运行标识；write/resize/close 的 owner 必须匹配。
read 使用独立字节游标，返回 data、base64、next、truncated、log_error。
每页最多 64 KiB；二进制/分段 UTF-8 应用 base64 恢复原字节。GUI 已处理。
上游 SSH、SFTP、Docker 等原始接口保留；推荐 Worker 使用上述工作区接口。

## 数据与安全

默认应用目录 `%APPDATA%/RemoteShellDesktop`，与 DSH/Codex 配置独立。
便携 EXE 解压目录不是稳定路径：首次启动把两个 MCP 程序复制到应用目录的 bin 中，客户端配置引用这里。
`management/control.json` 保存目标和工作区元数据；不保存密码或私钥内容。
`management/known_hosts` 初次复制用户已有的 known_hosts，此后独立管理；不改全局 SSH 配置。
未知主机可查看指纹并显式信任；已知密钥变化必须拒绝，不能通过界面覆盖。
后台仅允许监听 loopback；所有数据与工具接口使用每次启动随机令牌。
目录和敏感文件在 Windows 上设置当前用户专用的受保护 DACL，Unix 使用 0700/0600。
Shell 日志可能包含命令输出中的秘密，请按需删除记录。
同一本机账户的 MCP 客户端共享所有权限；owner 防止误操作，不是用户身份认证或安全隔离。

## 日志与生命周期

每个受管理 Shell/任务保留 1 MiB 游标历史，以及两个各最多 8 MiB 的磁盘日志段。
游标历史截断会明确报告；下载保留的日志不消耗其他读者的内容。最多保留 100 条记录，满后要求清理。
每服务器最多 4 个受管理活动 Shell/任务、2 个并行短操作；上游原始接口不受此管理层限制。
服务器断线不会切换本地或其他服务器，也不会重跑命令。
Docker 名称在创建时解析为完整 ID，之后对固定 ID 执行，防止同名容器替换后串线。
远程只使用 SSH/SFTP、POSIX Shell 及 Docker CLI，不安装远端 Node 或 Agent。

## 明确限制

- 不提供远程命令沙箱或 MCP 内置逐条命令审批。权限来自 SSH 用户和容器；容器不是完整安全保证。
- 交互式 Shell 展示用途、最近输入时间和实时输出；不会从 PTY 文本推断正在执行的命令或业务任务是否完成。
- 后台/SSH 终止后不恢复原 PTY、环境或程序；重启显示 interrupted，保留日志并要求显式新建。
- Ctrl+C/关闭连接不能保证终止所有脱离终端的远端子进程。
- 磁盘日志有界轮转，无法保留无限历史；突然断电可能损失尚未落盘的数据。
- 当前 GUI 面向 Linux SSH 宿主机及 SSH → Docker exec，不提供原生 Windows 远程 Shell。
- Agent 命名管道实现有构建验证，当前机器的真实连接验收使用私钥；未声称已完成 Agent 实机验收。
- 程序尚未购买 Windows 代码签名证书。系统可能显示未知发布者。
- 项目记忆、Worktree 分配、代码快照同步和 Superagent 调度属于后续项目系统，未混入通用 MCP。

## 构建与测试

Windows：Go 1.25.5、Node.js、npm；执行 `scripts/build-windows.ps1`。
依赖下载可设置过程级 ELECTRON_MIRROR / ELECTRON_BUILDER_BINARIES_MIRROR。
Electron 45 起需要显式执行 install.js，构建脚本已包含此步骤。

```powershell
go test ./...
go vet ./...
$env:REMOTE_SHELL_TEST_HOST='172.18.27.128'
$env:REMOTE_SHELL_TEST_USER='aitest'
$env:REMOTE_SHELL_TEST_KEY="$env:USERPROFILE/.ssh/id_ed25519"
$env:REMOTE_SHELL_TEST_CONTAINER='turboocr_demo'
go test ./internal/control -run TestRemoteAcceptance -v -count=1
node scripts/mcp-acceptance.mjs <隔离daemon.json> <工作区标识>
```

远程验收只在新建 `/tmp/remote-shell-accept-*` 中写入并清理，不写业务项目。
证据范围见 `VALIDATION.md`；不等同于所有 SSH 服务端、Docker 版本和客户端兼容性均已验收。

## SSH 密码连接

0.2.2 起，服务器编辑窗口选择“密码”后显示密码输入框并隐藏私钥路径。保存时使用 Windows 当前用户 DPAPI 加密，密文写入 control.json，连接和重启后自动解密使用。编辑时不回显密码，留空保留已保存密码；服务器地址或用户名改变时不复用原密码。切换到私钥/Agent 会移除已保存密码。密码模式不保存私钥字段，接口只返回 has_password 标记，不返回密码或密文。配置文件仍受当前用户 ACL 保护；复制配置到另一台机器/用户不保证能解密，需重新填写。非 Windows 平台暂不支持保存密码。此能力只覆盖标准 SSH password 认证，未验证 PAM/OTP。

升级：从托盘退出旧版 Remote Shell，关闭关联 MCP 客户端，再打开新版便携 EXE。保留原数据目录可继续使用配置和历史日志；退出会关闭当前连接。
