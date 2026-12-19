# EasyTier CLI Web UI

用浏览器操作 EasyTier CLI v2.6.4。Go 程序内嵌前端，运行时无需 Node.js、数据库或外部网页资源。Web UI 不会自动启动 EasyTier Core。

## 源码构建（Go 1.20+）

在解压后的项目目录执行 `go build -o easytier-webui.exe .`（Windows）或 `go build -o easytier-webui .`（Linux）。源码兼容 Go 1.20+；注意 **Go 1.21+ 的产物不再支持 Windows 7**，需要 Win7 支持请用 1.20.x 工具链（详见下方"交叉编译"）。

## 交叉编译

纯 Go 实现（零 CGO 依赖），`GOOS`/`GOARCH` 两个环境变量即可交叉编译任意平台，无需目标平台工具链：

```bash
# Windows x64（Win7 SP1+ 兼容，必须用 Go 1.20.x 工具链）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.buildVersion=$(date +%Y%m%d.%H%M)" -o easytier-webui-win7-x64.exe .

# Linux x64
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.buildVersion=$(date +%Y%m%d.%H%M)" -o easytier-webui-linux-x64 .

# 其他平台示例（按需，ldflags 同上可注入编译时间作为版本号）
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o easytier-webui-linux-arm64 .   # ARM 服务器/树莓派
GOOS=linux GOARCH=mipsle GOMIPS=softfloat CGO_ENABLED=0 go build -o easytier-webui-linux-mipsle .  # MIPS 路由器
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o easytier-webui-macos-arm64 .  # Apple Silicon
```

编译版本号说明：`-X main.buildVersion=<构建时间>` 注入后，`-version` 参数、
启动日志和页面右上角徽标都会显示（不注入则显示 `dev`）。

若无 Go 环境，可用 Docker 一条命令完成（含 Win7 目标，注意 Toolbox 类 VM 需
`--security-opt seccomp=unconfined`，否则 Go 运行时 `pthread_create` 被拦截）：

```bash
docker run --rm --security-opt seccomp=unconfined -v "$PWD":/src -w /src \
  m.daocloud.io/docker.io/library/golang:1.20.14 \
  sh -c 'GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o easytier-webui-win7-x64.exe .'
```

- **Windows 7 支持**：必须用 Go **1.20.x**（最后支持 Win7 的版本），编译时
  `go vet ./... && go test ./...` 建议一并执行；细节与改造说明见
  `docs/Win7构建说明.md`
- 发布包（双平台二进制 + 模板）见 `docs/release/`

## Windows 快速使用

在本目录打开 PowerShell，任选一种模式启动，随后访问 [本机控制台](http://127.0.0.1:18888/)。

```powershell
# 离线演示。所有请求都使用示例数据或仅校验参数，绝不启动 CLI
.\easytier-webui.exe -demo

# 正常使用（默认本机模式，仅本机回环可访问）。打开首页时通过 CLI 查询所选节点的 peer list
.\easytier-webui.exe

# 远程模式。允许经端口映射/反向代理对外提供服务（需登录认证）
.\easytier-webui.exe -mode remote
```

按 Ctrl+C 结束 Web UI。两种模式默认使用同一个 Web 端口，切换模式前先退出。演示只为部分列表提供数据，其他操作显示参数校验结果。

![离线演示](preview.png)

## 节点配置

程序默认优先读取可执行文件旁的 `config.json`，其次读取当前目录。也可用 `-config D:/tools/ui.json` 指定。改完配置后重启 Web UI 并刷新网页。

配置解析较宽松：支持 `//` 行注释与 `/* */` 块注释（字符串值内的 `//` 如 `tcp://` 不受影响）；未知字段自动忽略；`listen`/`cli`/`timeoutSeconds` 缺省时自动补默认值（`127.0.0.1:18888` / `easytier-cli` / `30`），`nodes` 必填。以上处理都会在启动日志中以"配置提示"打印。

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

- `listen` 是浏览器访问地址。默认 `-mode local` 只允许回环 IP（本机可信环境）；`-mode remote` 允许远程访问，此时依赖登录认证。**账号认证与角色**：首次运行自动创建内置管理员 admin/admin123（accounts.json，与 exe 同目录，初始登录强制改密）。三级角色：viewer 只读、operator 日常运维（系统工具写操作除外）、admin 全部；创建账号可选 viewer/operator，提升 admin 用"修改角色"。忘记密码时把 accounts.json 中对应用户的 `salt`/`hash` 字段清空并重启，密码自动恢复为 admin123（admin 强制改密，普通账号不强制），详见 `docs/账号与远程模式说明.md`。
- `nodes` 是 CLI 的 RPC 目标列表，首项为默认值。第二项是文档示例，请换成可达的真实 RPC 地址。地址支持域名（含 DDNS），WebUI 执行命令前会自动解析为 IP 传给 CLI（easytier-cli 的 `--rpc-portal` 仅接受 IP:端口），DDNS 地址每次执行都会重新解析。切换目标会重置实例选择。不要把 RPC 端口直接暴露在公网。
- 右上角参数按钮可选实例名称或 UUID、JSON 或 table 输出、详细模式和禁用列截断。默认范围由 CLI 决定，可能涉及多个实例。修改前请在确认框核对范围。
- `timeoutSeconds` 允许 1 到 600 秒。STUN 可能用时约 25 秒。请求超时后，先查询实际状态再决定是否重试。
- `allowServiceChanges` 默认关闭，仅限制系统服务修改。开启后允许安装、卸载、启动和停止 Web UI 所在计算机的服务，可能需要管理员权限。安装时 Core 参数每行一个，参数名和值分行，不要加 shell 引号。STUN 也从本机发起。
- `allowedOrigins` 是 Origin 校验白名单（数组），用于 remote 模式经端口映射/反向代理后浏览器 Origin 与 Host 不一致的场景。支持四种写法：`"*"` 允许所有来源（削弱 CSRF 防护，启动日志会提示，仅建议临时调试）；完整 Origin（如 `"http://aming-2.example.com:22349"`）精确匹配，兼容旧配置；**仅主机名**（如 `"192.168.1.221"`、`"aming-2.example.com"`）匹配该主机任意协议与端口，动态端口映射变化后无需改配置；`主机:端口`（如 `"192.168.1.221:22345"`）匹配该主机的指定端口。空数组时使用默认规则（Origin 与访问地址一致即放行）。
- 写操作先预览再确认。命令预览用于核对参数，后端直接执行参数数组，不使用 shell。运行配置、VPN 门户和凭证可能含有敏感内容，请妥善保存导出文件。

## 子路径反向代理（nginx）

前端所有 API 请求与页面跳转均使用相对路径（基于当前目录推导），因此支持 nginx 子路径剥离反代，无需任何后端配置；根路径直连部署不受影响。例如把 `http://主机:22345/cli/` 代理到本机 18888：

```nginx
location = /cli { return 301 /cli/; }   # 无斜杠入口跳转（可选）
location /cli/ {
    proxy_pass   http://127.0.0.1:18888/;   # 尾斜杠：剥离 /cli 前缀
    proxy_set_header Host $http_host;       # 关键：透传含端口的 Host，来源校验直接通过
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_buffering off;
}
```

- `proxy_pass` 尾斜杠是剥前缀写法：`/cli/api/catalog` → 后端 `/api/catalog`。
- `Host` 必须用 `$http_host`（含端口）。若用默认值或 `$host`（不含端口），来源校验会失败，需改为在 `allowedOrigins` 中加入对外访问地址（如 `"http://aming-2.example.com:22345"`）。
- 请通过 `/cli/`（带斜杠）或上面的 301 跳转访问，`/cli` 裸路径会被代理到后端根路径导致相对资源 404。
- 服务端须以 `-mode remote` 运行；会话 Cookie `Path=/` 对子路径天然有效。

## 功能范围

界面对应 v2.6.4 帮助列出的 [40 个操作](testdata/commands-v2.6.4.txt)，另有帮助和版本查询。其他版本新增的命令需要同步更新 `catalog.go`。

| 分组   | 功能                                            |
| ---- | --------------------------------------------- |
| 网络概览 | 对等节点、IPv6、外部网络、节点信息与配置、路由、节点中心、统计及 Prometheus |
| 连接管理 | 连接器、映射监听、端口转发、VPN 门户、代理、STUN                  |
| 访问控制 | TCP / UDP 白名单、ACL 统计、临时凭证生成与撤销                |
| 系统工具 | 日志级别、系统服务、Shell 补全、CLI 帮助和版本                  |

默认 JSON 输出自动转为表格，支持搜索、排序、分页、详情、复制、下载和查看原始内容。点击列表行可查看详情，部分记录支持预填移除或撤销表单，请手工核对未识别的字段。文本、补全脚本和 CLI 表格保留原样。详细模式的字段由 CLI 决定，节点统计卡片使用普通 JSON 列表计算。每个输出流最多保留 8 MiB。

## 构建与隔离测试

使用 Go 1.20 或更新版本（Go 1.21+ 产物不支持 Windows 7，Win7 目标见"交叉编译"一节）。在本目录执行以下命令。

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o easytier-webui.exe .
```

Go 测试以测试进程模拟 CLI，从帮助快照检查命令覆盖范围。可选浏览器测试需预装 Playwright 和 Chromium，也可设置 CHROME 为 Chrome 路径，随后执行 `node tests/browser.cjs`。它使用临时回环端口、离线演示模式和不存在的 CLI，不访问实际节点。

[上游 v2.6.4 CLI 源码](https://github.com/EasyTier/EasyTier/blob/v2.6.4/easytier/src/easytier-cli.rs)
