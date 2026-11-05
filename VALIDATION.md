# Windows 验收记录 · 2026-11-04

## 交付物

- 仓库 `D:/codes/remote-shell-mcp`，分支 `feat/management-console`，上游基线 `e2e35f6`。
- 未提交 / 推送 / 发布。未修改 DSH 或 Codex 的客户端配置。
- `dist/desktop/Remote-Shell-0.2.0-Windows-x64.exe`，116794179 字节。
- SHA256 `924dfde0555b402f215b34ba7b4e5f77f9e9b17373bb4aafe411093038937b57`。
- Electron 45.2.2；Go 1.25.5；Windows x64；本地版本 0.2.0-local。
- 新应用运行在 `%APPDATA%/RemoteShellDesktop`，已预填 128 和 turboocr_demo 两个工作区。
  容器工作区目录 `/app/ai-fs-serving-rust`；宿主机默认目录 `/tmp`，可在界面编辑。

## 自动化与构建

`scripts/build-windows.ps1` 已实际执行成功，包含：

- `go test ./...` 全部包通过，网络验收默认跳过；无测试的上游包不视为已全面覆盖。
- `go vet ./...` 通过。
- 两个 Windows Go 可执行程序构建通过。
- `npm ci`、显式安装 Electron、electron-builder 便携 EXE 构建通过。
- JS 语法检查、`git diff --check` 通过。

专项回归覆盖：独立读取、字节游标、日志轮转、重启归档、绑定保存、非法目录与 Shell 拒绝、
owner 误操作拒绝、已知主机密钥变化拒绝、Windows 当前账户专用 ACL。
修复了上游 Windows lock PID 读取、测试 HOME/USERPROFILE 隔离与文件错误类型判断。
当前环境未运行 Go race detector，未声称完成所有并发调度时序的验证。

## 真实 SSH 与 Docker 验收

使用 aitest@172.18.27.128，保持 Host Key 校验。
写入测试只在新建 `/tmp/remote-shell-accept-*` 内进行并清理。
以下为最终源码的独立验收实际输出：

```text
=== RUN   TestRemoteAcceptance
    remote_test.go:67: HOST_JOB_OK cwd=/tmp/remote-shell-accept-BJlgDi exit=7 output="ai-gpu-a100-128\r\n/tmp/remote-shell-accept-BJlgDi\r\nLinux\r\nafter"
    remote_test.go:79: MULTI_SHELL_STATE_AND_CURSOR_OK
    remote_test.go:89: MISSING_CWD_NO_FALLBACK_OK
    remote_test.go:112: DOCKER_JOB_OK container=5c329dcbf3210913fd74dd1c60b5de1af588e75c3dc1e5c2103f9207e6088772 cwd=/tmp/remote-shell-accept-lfPsTA output="5c329dcbf321\r\n/tmp/remote-shell-accept-lfPsTA\r\nLinux\r\ndocker-after"
    remote_test.go:131: HOST_AND_DOCKER_WORKSPACES_CONCURRENT_OK
    remote_test.go:134: DOCKER_PTY_STATE_OK
    remote_test.go:145: RESTART_LOG_PERSISTENCE_OK 001
    remote_test.go:155: DISCONNECT_FAILS_CLOSED_OK
--- PASS: TestRemoteAcceptance (13.98s)
PASS
ok  	github.com/jaenster/remote-shell-mcp/internal/control	15.332s
```

## 实际 MCP 协议

通过 stdio MCP 初始化与 tools/call 执行，使用最终便携包复制出的客户端程序，连接新应用后台。
最后一条命令只读，没有在业务项目中创建或修改文件。

```text
MCP_STDIO_INITIALIZE_AND_TOOLS_OK 65
MCP_WORKSPACE_LIST_OK 2
MCP_CONTAINER_JOB_OK "5c329dcbf321\r\n/app/ai-fs-serving-rust\r\nLinux\r\n"
```

## 最终便携包启动

直接运行交付 EXE，以隔离 REMOTE_SHELL_DESKTOP_DATA 执行启动烟测，实际记录：

```json
{
  "page": "http://127.0.0.1:51962/ui",
  "title": "Remote Shell",
  "targets": 0,
  "daemon": 26912,
  "packaged": true
}
```

测试确认 packaged=true、标题正常、后台可认证，退出后 daemon.json 已移除。
两个 MCP 二进制被复制到应用固定目录的 bin，而非引用便携 EXE 的临时解压目录。
这是实际可执行程序启动检查；没有通过原生 Electron UI 自动化声称覆盖全部菜单与托盘交互。

## 图形界面实际操作

通过浏览器操作与截图验证同一后台内置页面：
添加服务器、连接 SSH、保存容器工作区、运行任务并显示 exit 0、创建命名 Shell、直接终端输入 hostname/pwd/uname。
实际返回容器 5c329dcbf321、/tmp、Linux。

![交互终端实际输出](docs/console-acceptance.png)

## 边界

本机控制台与 MCP 实际链路已验证，不等于全部 SSH 服务端 / 容器 / 客户端兼容性验证。
没有远程沙箱、跨用户授权隔离、PTY 崩溃恢复、无限日志或业务目标完成自动判定。
详细生命周期、数据目录和使用方式见 DEVELOPMENT.md。

## 0.2.1 密码认证回归

`TestPasswordConnectionLifecycle` 使用本机临时 SSH 服务，实际完成密码握手，覆盖正确/错误/缺失密码、断开重连需重新输入、重启不保留密码、密码模式忽略私钥、主机密钥变更拒绝连接。检查控制台列表和测试数据目录没有测试密码。没有使用或修改真实服务器账号密码；128 的真实密码认证及 PAM/OTP 未验证。

隔离控制台实际操作已确认：服务器认证方式可选密码，保存后连接弹出密码框，取消不执行命令。界面证据：`docs/password-dialog.png`。

新版完整 `go test ./...`、`go vet ./...` 和 JavaScript 语法检查通过。打包版 Electron（win-unpacked）在独立数据目录实际启动：`packaged=true`，标题 Remote Shell，后台认证成功并正常退出；没有替换正在运行的旧版应用。

最终便携 EXE 同样在独立 profile 实际启动并正常退出（packaged=true，后台认证成功）。0.2.1 SHA256：`9833D8BE464C0D96B013DDBA97E516675A6366EFABCEA74AA0D3DFF0EE575146`。

## 0.2.2 保存密码

Windows 本机临时 SSH 服务回归通过：DPAPI 密文保存、无明文泄漏、列表不返回密文、断开与服务重启后无需再次传密码即可完成 SSH 登录；编辑留空保留密码。原有临时密码、错误密码和 Host Key 拒绝测试保留。未使用真实服务器密码验证。

0.2.2 控制台实际操作确认：密码模式显示 SSH 密码输入框、隐藏私钥路径；截图 `docs/saved-password-form.png`。新版打包目录 Electron 在独立 profile 启动通过（packaged=true），没有替换用户运行中的旧应用。

## 0.2.3 CI ACL test repair

GitHub Windows runner serializes its Administrator SID as SDDL LA. The ACL test now compares binary SIDs and verifies the single allowed ACE mask, rather than matching the numeric SID in SDDL. Production ACL behavior is unchanged. Local Windows ACL regression passed.

## 2026-11-05 direct-target candidate 0.2.5

- Added target_id / optional cwd, container, shell to managed workspace_open and workspace_run. No saved workspace is created.
- Saved SSH authentication, host-key verification, container ID pinning, output cursors, owner tags, per-target concurrency limit and fail-closed execution remain on the existing managed-run path.
- `go test ./...` and `go vet ./...`: pass. Direct input validation and no implicit workspace persistence covered.
- DSH integration: official 0.2.2-rc.1 ToolRuntime -> actual stdio MCP -> isolated daemon -> a maintainer SSH host / test container passes. Host cwd resolves to the remote login directory; container explicit /tmp. Saved workspaces null and project environment bindings empty. Wrong cwd and cross-chat write denied. No business file writes.
- Packaged desktop executable startup tested with isolated REMOTE_SHELL_DESKTOP_DATA and REMOTE_SHELL_DESKTOP_SMOKE=1; desktop-smoke.json confirms packaged=true and title Remote Shell; temporary daemon shuts down.
- Deployment must update the Desktop executable as well as stable binaries; launching an old portable executable can copy its bundled old binaries back on startup.
- The above section records pre-release test evidence.

## 0.2.6 configurable active limits (2026-11-05)

- `go test ./...`, `go vet ./...`, JavaScript syntax check: passed.
- Regression: legacy default 4; global override; per-target inheritance/override; host and containers share quota; completed records excluded; other target unaffected; reducing limit preserves running records; invalid values rejected; restart persistence; failed-save rollback.
- Isolated browser using candidate daemon: global 8 saved, inherited card 0/8; server override 12 saved, card 0/12. Screenshot: `dist/configurable-limits/limits-ui.png`.
- Production configuration/binaries not replaced. Real-server high-concurrency and installed Electron interaction not validated in this round. SSH server quotas remain independent.
- Candidate portable `Remote-Shell-0.2.6-Windows-x64.exe`: isolated Electron startup passed (`packaged: true`, target count 0). SHA256: `3BAA2104559160F7D0B33292E585AC13F4D0431BBBF425DB63A383E87A610764`.
