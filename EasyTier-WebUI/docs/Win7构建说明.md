# EasyTier-WebUI Win7 兼容版构建说明

> 产物：`docs/EasyTier-WebUI-windows-amd64/easytier-webui-win7-x64.exe`（5.0 MB）
> 工具链：Go **1.20.14**（最后一个支持 Windows 7 的 Go 版本）
> 与作者原版（Go 1.24，仅 Win10+）的功能完全一致，config.json 通用

## 一、核查结论（为何原版在 Win7 无法运行）

1. **工具链限制**：go.mod 要求 Go 1.24，而 Go 1.21 起不再支持 Windows 7，
   1.20 是最后一个支持 Win7 的版本。
2. **代码使用了 Go 1.22+ 特性**：
   - `ServeMux` 方法路由模式（`"GET /api/catalog"` 等，Go 1.22 才支持，
     旧 Go 下启动即 panic）
   - `slices` 标准库包（Go 1.21 才有）
3. **隐藏最深的一点**：`build()` 中 `act = &a` 取**循环变量地址**，
   依赖 Go 1.22 起"循环变量按迭代独立"的新语义——Go 1.20 下该指针
   指向共享的循环变量本体，会错误地选中组内最后一个 action
   （测试矩阵 fail 全部印证了这一点）。这不是纯语法问题，
   而是**真实的功能 bug**（在旧 Go 下所有命令都会构建成组内最后一个操作）。

## 二、源码修改（3 个文件，新旧 Go 均可编译，行为不变）

| 文件 | 修改 |
|---|---|
| main.go | ① 移除 `slices` 依赖，新增 `hasOption()` 辅助函数；② `ServeMux` 方法路由模式改为 handler 内手动检查 HTTP 方法（非 GET/POST 返回 405，与原行为一致）；③ `act = &a` 改为显式拷贝 `found := a; act = &found`，修复上述循环变量 bug |
| main_test.go | `slices.Sort/Equal/Contains` 替换为 `sort.Strings` + `equalStr/containsStr` 辅助函数 |
| go.mod | `go 1.24` → `go 1.20` |

修改后的源码用 **Go 1.20.14 全量验证通过**：`go vet ./...` +
`go test ./...`（40 命令覆盖、参数拼装、进程执行、HTTP 来源校验等全部用例）
全部 PASS；Windows exe 导入表仅依赖 `kernel32.dll`
（Go 运行时其余 Win32 API 均为运行时动态解析，Win7 SP1 全兼容）。
用现代 Go（1.24+）重新编译同样有效，产物继续支持 Win10/11。

## 三、构建方法

工具链：Docker 镜像 `m.daocloud.io/docker.io/library/golang:1.20.14`
（注意容器需 `--security-opt seccomp=unconfined`，否则 Go 运行时
`pthread_create` 会被 Docker Toolbox 默认 seccomp 拦截）。

```bash
docker run --rm --security-opt seccomp=unconfined \
  -v <源码目录>:/src -w /src \
  m.daocloud.io/docker.io/library/golang:1.20.14 \
  sh -c 'go vet ./... && go test ./... && \
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o easytier-webui-win7-x64.exe .'
```

Linux 版（Win7 不适用，仅记录）：同容器去掉 GOOS/GOARCH 即可。

## 四、Win7 使用注意

1. 运行前提同 README：exe 旁放 `config.json`，
   `cli` 指向 easytier-cli（可用本项目 `artifacts/win-x64` 的
   `easytier-cli-win-x64-2.7.1.exe`），`listen` 保持回环地址
2. 若管理云主机上的共享节点（RPC 绑定 127.0.0.1:15888），
   需先建 SSH 隧道到云主机，config.json 节点地址填隧道侧 `127.0.0.1:15888`
3. `-demo` 离线演示模式在 Win7 下同样可用
