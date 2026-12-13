# MIPS / MIPSLE / ARMV7 修改与编译说明

> 适用版本：EasyTier 仓库 HEAD（2.7.1 开发版，2026-12-14 快照）
> 目标平台：MIPS32（大小端各一）与 ARMv7 hard-float，静态链接 musl C 库，
> 可在 OpenWrt 等嵌入式 Linux 路由器 / 树莓派 2-4 上直接运行
> 变更均保留在工作区**未提交**（仓库无推送权限），可用 `git diff` 查看全部改动

## 一、代码修改清单

### 1. MIPS32 原子指令兼容修复（必改，否则编译失败/运行异常）

| 文件 | 改动 |
|---|---|
| `easytier-core/src/peers/conn/peer_session.rs` | `std::sync::atomic::AtomicU64` → `atomic_shim::AtomicU64`（两处 static 变量：`SESSION_SEQ_0`、`SESSION_SEQ_1`，及对应 use 声明） |

**原因**：MIPS32 架构没有原生的 64 位原子指令（ll64/sc64），LLVM 对
`AtomicU64` 的生成代码会走 LLVM 的 Outlined Atomics 路径或直接链接失败。
上游近期提交引入了 std `AtomicU64`，在 x86/ARM 上无感，MIPS 上致命。
`atomic_shim` crate 在 32 位平台上用互斥锁模拟 64 位原子，功能等价。
crate 已在 `easytier-core/Cargo.toml` 依赖列表中（其他文件早有先例）。

### 2. easytier-mini 新增 `--proxy-networks` 参数（增强，可选）

| 文件 | 改动 |
|---|---|
| `easytier-contrib/easytier-mini/src/main.rs` | CLI 解析中新增 `-n/--proxy-networks` 参数，语义与 core 完整版一致 |

**说明**：
- mini 的 TOML 配置中 `[[proxy_network]] cidr = "..."` **本来就会生效**
  （compact 运行时 `proxy_enabled = cfg!(feature = "smoltcp")`，mini 启用了
  smoltcp，已在路由器实测）。本改动只是补齐命令行入口。
- 支持语法：`-n 192.168.1.0/24`（普通代理）与
  `-n 10.1.1.0/24->10.7.0.0/24`（映射代理，`->` 前为本机可见网段），
  逗号分隔或多次传参均可。
- 该参数仅在与 `--config` 一起使用时写入配置（mini 无纯 CLI 运行模式）。

### 3. mini 体积裁剪（增强，可选）

| 文件 | 改动 |
|---|---|
| `Cargo.toml`（工作区根） | `[profile.mini]` 增加 `lto = "fat"`、`codegen-units = 1` |

原有 `opt-level = "z"`、`strip = "symbols"` 保持不变。

## 二、编译配方

### core / cli（与 CI core.yml "Build (MIPS)" 一致）

```bash
# 以 mips（大端）为例，mipsle 目标替换为 mipsel-unknown-linux-musl
export RUSTC_BOOTSTRAP=1
export BINDGEN_EXTRA_CLANG_ARGS="--sysroot=/opt/musl_gcc/mips-unknown-linux-muslsf/mips-unknown-linux-muslsf/sysroot"
cargo build -r --target mips-unknown-linux-musl \
  -Z build-std=std,panic_abort \
  --package=easytier --features=jemalloc
```

编译完成后用工具链 strip（**不要 UPX**，原因见下）：

```bash
/opt/musl_gcc/mips-unknown-linux-muslsf/bin/mips-unknown-linux-muslsf-strip \
  target/mips-unknown-linux-musl/release/easytier-core
```

### mini

直接使用仓库自带脚本 `easytier-contrib/easytier-mini/build-mips.sh`（含
immediate-abort panic 策略、optimize_for_size、musl 工具链路径注入），
仓库根需存在 `musl_gcc` 符号链接指向 `/opt/musl_gcc`。

### ARMv7（树莓派 2-4 等硬浮点设备）

```bash
export CARGO_TARGET_ARMV7_UNKNOWN_LINUX_MUSLEABIHF_LINKER=armv7-unknown-linux-musleabihf-gcc
export BINDGEN_EXTRA_CLANG_ARGS="--sysroot=/opt/musl_gcc/armv7-unknown-linux-musleabihf/armv7-unknown-linux-musleabihf/sysroot"
cargo build -r --target armv7-unknown-linux-musleabihf \
  -Z build-std=std,panic_abort \
  --package=easytier --features=jemalloc
```

注意：armv7 目标**必须显式指定链接器**（rustc 默认会误用宿主链接器报
"relocations in generic ELF"）。镜像内工具链与 Rust target 三元组同名
（`armv7-unknown-linux-musleabihf`），`build.sh` / `build-mini.sh` 均已内置该映射。

### 关键点说明

| 项目 | 说明 |
|---|---|
| `-Z build-std` | musl 目标的 std 由源码编译，`panic_abort` 用于 core（崩溃直接终止不留壳进程） |
| `--features=jemalloc` | core 用 jemalloc 分配器（CI 同配置）；mini 不用（系统 musl malloc 更小） |
| `-Z build-std-features=optimize_for_size` | mini 专用，std 以体积优先编译 |
| `immediate-abort` | mini 的 panic 策略（经 build-mips.sh 的 rustc wrapper 注入） |
| BINDGEN sysroot | bindgen 需要 musl 目标 sysroot 头文件 |
| **不做 UPX** | MIPS 路由器内核与 UPX 自解压 stub 不兼容，实测加壳后 `Segmentation fault`（官方 UPX 版 core 同样崩）；改用工具链 strip |

## 三、产物与验证

产物位于容器 `/data/out/<target>/`（core+cli）与 `/data/out-mini/<target>/`（mini），
对应宿主机 `G:\Docker_Toolbox\v_data\easytier_build\out[-mini]\`：

| 产物 | 实测大小 | file 检测结果 |
|---|---|---|
| easytier-core（mips） | 31 MB | ELF 32-bit MSB, MIPS, MIPS32 rel2, statically linked, stripped |
| easytier-cli（mips） | ~8 MB | 同上 |
| easytier-core（mipsel） | 31 MB | ELF 32-bit LSB, MIPS, MIPS32 rel2, statically linked, stripped |
| easytier-cli（mipsel） | ~8 MB | 同上 |
| easytier-mini（mips） | ~6 MB | ELF 32-bit MSB, MIPS, MIPS32 rel2, statically linked, stripped |
| easytier-mini（mipsel） | ~6 MB | 同上 |

已在 OpenWrt MIPS 路由器实测：**mini 版运行正常**（含 TOML proxy_network
与 `--proxy-networks` 参数）；无 UPX 的 core 格式与 mini 一致，待上机验证。

## 四、已知问题与说明

1. **UPX 与 MIPS 路由器不兼容**：CI 对 easytier-core/cli 的 `upx --lzma --best`
   加壳在本项目目标路由器（OpenWrt，内核较老）上启动即段错误。如需分发，
   建议对 MIPS 目标禁用 UPX。
2. **mini 与官方发布版体积差约 1MB**：官方 easytier-mini 2.7.0 来自独立仓库
   （依赖 crates.io 的 2.7.0 库），本仓库 contrib 版基于 HEAD（2.7.1），
   体积增长来自版本演进的新增代码与依赖更新，功能为官方超集
   （多 `--proxy-networks`），已确认保留当前版本。
3. **网络环境**：构建依赖 GitHub 与 crates.io，镜像内已配置
   `git insteadOf` 走 gh-proxy.com 加速；crates.io 直连。
