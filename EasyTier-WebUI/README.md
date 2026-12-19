# EasyTier CLI Web UI

用浏览器操作 EasyTier CLI v2.6.4。Go 程序内嵌前端，运行时无需 Node.js、数据库或外部网页资源。Web UI 不会自动启动 EasyTier Core。

## 源码构建（Go 1.24+）

在解压后的项目目录执行 `go build -o easytier-webui.exe .`（Windows）或 `go build -o easytier-webui .`（Linux）。

## Windows 快速使用

在本目录打开 PowerShell，任选一种模式启动，随后访问 [本机控制台](http://127.0.0.1:18888/)。

```powershell
# 离线演示。所有请求都使用示例数据或仅校验参数，绝不启动 CLI
.\easytier-webui.exe -demo

# 正常使用。打开首页时通过 CLI 查询所选节点的 peer list
.\easytier-webui.exe
```

按 Ctrl+C 结束 Web UI。两种模式默认使用同一个 Web 端口，切换模式前先退出。演示只为部分列表提供数据，其他操作显示参数校验结果。

![离线演示](preview.png)

## 节点配置

程序默认优先读取可执行文件旁的 `config.json`，其次读取当前目录。也可用 `-config D:/tools/ui.json` 指定。改完配置后重启 Web UI 并刷新网页。

随附配置默认查找 easytier-cli。若需指定完整路径，请修改 `cli`，或将它设为 `easytier-cli` 并把 CLI 放在配置旁或 PATH 目录中。Windows 路径可使用正斜杠。

```json
{
  "listen": "127.0.0.1:18888",
  "cli": "easytier-cli",
  "timeoutSeconds": 30,
  "allowServiceChanges": false,
  "nodes": [
    {"name": "本机节点", "address": "127.0.0.1:15888"},
    {"name": "办公节点", "address": "192.0.2.20:15888"}
  ]
}
```

- `listen` 是浏览器访问地址，只允许回环 IP。Web UI 无账号认证，适合可信的单用户环境。
- `nodes` 是 CLI 的 RPC 目标列表，首项为默认值。第二项是文档示例，请换成可达的真实 RPC 地址。切换目标会重置实例选择。不要把 RPC 端口直接暴露在公网。
- 右上角参数按钮可选实例名称或 UUID、JSON 或 table 输出、详细模式和禁用列截断。默认范围由 CLI 决定，可能涉及多个实例。修改前请在确认框核对范围。
- `timeoutSeconds` 允许 1 到 600 秒。STUN 可能用时约 25 秒。请求超时后，先查询实际状态再决定是否重试。
- `allowServiceChanges` 默认关闭，仅限制系统服务修改。开启后允许安装、卸载、启动和停止 Web UI 所在计算机的服务，可能需要管理员权限。安装时 Core 参数每行一个，参数名和值分行，不要加 shell 引号。STUN 也从本机发起。
- 写操作先预览再确认。命令预览用于核对参数，后端直接执行参数数组，不使用 shell。运行配置、VPN 门户和凭证可能含有敏感内容，请妥善保存导出文件。

## 功能范围

界面对应 v2.6.4 帮助列出的 [40 个操作](testdata/commands-v2.6.4.txt)，另有帮助和版本查询。其他版本新增的命令需要同步更新 `catalog.go`。

| 分组 | 功能 |
| --- | --- |
| 网络概览 | 对等节点、IPv6、外部网络、节点信息与配置、路由、节点中心、统计及 Prometheus |
| 连接管理 | 连接器、映射监听、端口转发、VPN 门户、代理、STUN |
| 访问控制 | TCP / UDP 白名单、ACL 统计、临时凭证生成与撤销 |
| 系统工具 | 日志级别、系统服务、Shell 补全、CLI 帮助和版本 |

默认 JSON 输出自动转为表格，支持搜索、排序、分页、详情、复制、下载和查看原始内容。点击列表行可查看详情，部分记录支持预填移除或撤销表单，请手工核对未识别的字段。文本、补全脚本和 CLI 表格保留原样。详细模式的字段由 CLI 决定，节点统计卡片使用普通 JSON 列表计算。每个输出流最多保留 8 MiB。

## 构建与隔离测试

使用 Go 1.24 或更新版本。在本目录执行以下命令。

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o easytier-webui.exe .
```

Go 测试以测试进程模拟 CLI，从帮助快照检查命令覆盖范围。可选浏览器测试需预装 Playwright 和 Chromium，也可设置 CHROME 为 Chrome 路径，随后执行 `node tests/browser.cjs`。它使用临时回环端口、离线演示模式和不存在的 CLI，不访问实际节点。

[上游 v2.6.4 CLI 源码](https://github.com/EasyTier/EasyTier/blob/v2.6.4/easytier/src/easytier-cli.rs)

