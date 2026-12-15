# easytier-cross-builder:mipsamrv7 镜像编译操作手册

> 目标读者：零基础使用者。拿到 **EasyTier 源码** + **easytier-cross-builder:mipsamrv7 镜像**
> 后，按本手册一步步操作即可编译出 MIPS / MIPSLE / ARMV7 架构的 easytier-core、
> easytier-cli、easytier-mini 可执行文件。
> 阅读时间约 10 分钟，操作时间约 40-90 分钟（编译为主，机器自动跑）。

## 〇、整体架构（先看懂再动手）

```
Windows 宿主机 (G:\Docker_Toolbox\v_data)
   │  VirtualBox 共享文件夹
   ▼
Docker Toolbox 虚拟机 (default, /c/v_data)
   │  docker bind mount
   ▼
编译容器 et-build (镜像: easytier-cross-builder:mipsamrv7)
   └─ /data = /c/v_data/easytier_build   ← 宿主机与容器交换文件的中转站
```

三个目录的对应关系（**记住这个，后面全靠它交换文件**）：

| 宿主机 Windows | 虚拟机 | 容器内 |
|---|---|---|
| `G:\Docker_Toolbox\v_data\easytier_build` | `/c/v_data/easytier_build` | `/data` |

产物从容器写到 `/data/out*/`，自动出现在虚拟机 `/c/v_data/easytier_build/out*/`，
最终出现在 Windows 的 `G:\Docker_Toolbox\v_data\easytier_build\out*\`。

## 一、前置条件检查

1. **VirtualBox 虚拟机 `default` 正在运行**（Docker Quickstart Terminal 打开即会启动）
2. **镜像已导入**。在虚拟机 SSH 终端执行：

   ```bash
   docker images | grep easytier-cross-builder:mipsamrv7
   ```

   有输出则就绪。没有的话，把 `easytier-cross-builder:mipsamrv7.tar` 拷到
   `G:\Docker_Toolbox\v_data\`，然后：

   ```bash
   docker load -i /c/v_data/easytier-builder.tar   # 文件名按实际替换
   ```

3. **SSH 连接虚拟机**（所有命令都在这个终端里敲）：

   ```
   地址: 127.0.0.1  端口: 7652  用户: docker  密码: tcuser
   ```

   （PuTTY / Windows 自带 `ssh -p 7652 docker@127.0.0.1` 均可；
   旧配置若用 192.168.99.100:22 亦可）

## 二、编译步骤

### 步骤 1：打包源码到共享目录

在 **Windows 宿主机 PowerShell**（非 SSH 终端）执行。假设源码在
`E:\codeup\tmpapp\EasyTier`：

```powershell
cd E:\codeup\tmpapp
tar --exclude='EasyTier/.git' --exclude='EasyTier/target' `
    --exclude='EasyTier/musl_gcc' --exclude='*/node_modules*' `
    --exclude='EasyTier/easytier-gui/dist' --exclude='EasyTier/easytier-web/frontend/dist' `
    --exclude='*/.venv*' `
    -czf G:\Docker_Toolbox\v_data\easytier_build\easytier-src.tar.gz EasyTier
```

> 排除项的意义：.git 和 target 不参与编译（体积大）；gui/web 前端 dist
> 需要单独构建流程，本手册只编译 CLI/mini 程序，不需要它们。

完成后 `easytier-src.tar.gz`（约 100-200MB）会出现在共享目录。

### 步骤 2：一键编译（镜像内置 `/build-all.sh`，编译完容器自动移除）

镜像内置了 `/build-all.sh`、`/build.sh`、`/build-mini.sh`，**无需常驻容器**，
每条命令从镜像直接启动一次性容器，编译完自动删除：

```bash
# 编译单架构 mini（默认，内存占用低，推荐 4GB 环境使用）
docker run --rm --security-opt seccomp=unconfined \
  -v /c/v_data/easytier_build:/data easytier-cross-builder:mipsamrv7 /build-all.sh mips

# 编译全部 3 个架构的 mini（约 40-60 分钟）
docker run --rm --security-opt seccomp=unconfined \
  -v /c/v_data/easytier_build:/data easytier-cross-builder:mipsamrv7 /build-all.sh all
```

**参数说明**（不传参数或传 `--help` 会打印帮助）：

| 参数 | 编译内容 | 内存需求 |
|---|---|---|
| `all` / `mips` / `mipsel` / `armv7` | **仅 mini**（默认） | 低，4GB 环境可用 |
| `core-mips` / `core-mipsel` / `core-armv7` / `core-all` | easytier-core + easytier-cli（**需显式指定**） | **高**：LTO 链接峰值 >3.5GB，建议 8GB+ 内存并确认 swap 可用 |

> core 的全程序 LTO 优化会把全部依赖的中间代码装入单个进程，
> 峰值内存超过 3.5GB。在 4GB 编译机上强行运行会触发 OOM 连带
> docker 守护进程崩溃（实测），因此脚本设计为必须显式指定 core。

> 📡 **离线编译**：mini（`all`/`mips`/`mipsel`/`armv7`）的全部依赖已烧进
> 镜像缓存，脚本强制离线模式（`CARGO_NET_OFFLINE=true`），**无需联网即可
> 完成编译**（已用 `--network none` 断网容器实测三个架构全部成功）。
> `core-*` 的 jemalloc 等部分依赖未入缓存，首次编译 core 需要联网；
> 之后相同依赖走缓存。
> 注意：若升级源码引入了新依赖，离线编译会报"找不到 crate"，此时临时
> 联网跑一次（或注释 `build-mini.sh` 中的 `CARGO_NET_OFFLINE` 行）即可补齐缓存。

> ⚠️ `--security-opt seccomp=unconfined` **必须带上**：本环境的
> Docker 19.03 seccomp 默认策略会拦截新 glibc 的 `clone3` 系统调用，
> 导致容器内所有线程创建失败（表现为编译莫名崩溃）。
>
> ⚠️ 前台运行时 **SSH 断开会中断编译**。长任务建议后台执行：
>
> ```bash
> nohup docker run --rm --security-opt seccomp=unconfined \
>   -v /c/v_data/easytier_build:/data easytier-cross-builder:mipsamrv7 /build-all.sh all \
>   > /c/v_data/easytier_build/build.log 2>&1 &
> tail -f /c/v_data/easytier_build/build.log    # 观察进度，Ctrl-C 不影响编译
> ```

### 步骤 3：自定义编译脚本（可选）

把脚本放到挂载目录（Windows 侧 `G:\Docker_Toolbox\v_data\easytier_build\`），
通过 `/data` 路径执行——例如 `build-all-xx.sh`（镜像内已带构建三件套脚本，
自定义脚本可调用 `/build.sh <target>`、`/build-mini.sh <mips|mipsel|armv7>`）：

```bash
docker run --rm --security-opt seccomp=unconfined \
  -v /c/v_data/easytier_build:/data easytier-cross-builder:mipsamrv7 /data/build-all-xx.sh mipsle
```

### 步骤 4：获取产物

编译完成后，产物自动出现在 **Windows** 的。文件名自动带上架构与版本号
（版本从源码 Cargo.toml 动态提取，下例以 2.7.1 为例）：

| 目录 | 内容 |
|---|---|
| `G:\Docker_Toolbox\v_data\easytier_build\out\mips-unknown-linux-musl\` | easytier-core-mips-2.7.1、easytier-cli-mips-2.7.1（大端） |
| `G:\...\out\mipsel-unknown-linux-musl\` | easytier-core-mipsel-2.7.1、easytier-cli-mipsel-2.7.1（小端） |
| `G:\...\out\armv7-unknown-linux-musleabihf\` | easytier-core-armv7-2.7.1、easytier-cli-armv7-2.7.1（ARMv7 hard-float，树莓派 2-4 等） |
| `G:\...\out-mini\mips-unknown-linux-musl\` | easytier-mini-mips-2.7.1（大端） |
| `G:\...\out-mini\mipsel-unknown-linux-musl\` | easytier-mini-mipsel-2.7.1（小端） |
| `G:\...\out-mini\armv7-unknown-linux-musleabihf\` | easytier-mini-armv7-2.7.1（ARMv7） |

### 步骤 5：验证产物格式

```bash
docker run --rm --security-opt seccomp=unconfined \
  -v /c/v_data/easytier_build:/data easytier-cross-builder:mipsamrv7 \
  file /data/out/mips-unknown-linux-musl/* /data/out-mini/mipsel-unknown-linux-musl/*
```

正确输出应类似：

```
easytier-core-mips-2.7.1:  ELF 32-bit MSB executable, MIPS, MIPS32 rel2, statically linked, stripped
easytier-mini-mipsel-2.7.1:  ELF 32-bit LSB executable, MIPS, MIPS32 rel2, statically linked, stripped
```

MSB = 大端（mips），LSB = 小端（mipsel）。

## 三、只编译单个目标（可选）

不想编整套时，单跑一个二进制组（镜像内置脚本，容器用完即删）：

```bash
docker run --rm --security-opt seccomp=unconfined -v /c/v_data/easytier_build:/data \
  easytier-cross-builder:mipsamrv7 /build.sh mips-unknown-linux-musl         # core+cli 大端
docker run --rm --security-opt seccomp=unconfined -v /c/v_data/easytier_build:/data \
  easytier-cross-builder:mipsamrv7 /build.sh armv7-unknown-linux-musleabihf  # core+cli ARMv7
docker run --rm --security-opt seccomp=unconfined -v /c/v_data/easytier_build:/data \
  easytier-cross-builder:mipsamrv7 /build-mini.sh armv7                      # mini ARMv7
```

## 四、常见问题排查

| 现象 | 原因与解决 |
|---|---|
| 容器里看不到刚放进去的脚本/源码包 | VirtualBox 共享目录偶发同步延迟，等几秒重试，或重启虚拟机后重挂 |
| 编译启动即失败，日志大量 `thread 'xxx' panicked ... failed to spawn thread` | 忘了 `--security-opt seccomp=unconfined`，补上该参数重跑 |
| SSH 断开后编译中断 | `docker run` 前台运行会随会话终止，长任务用 nohup 后台方式（见步骤 2） |
| 提示"已有编译任务在运行" | 上一个编译容器还在跑（锁 `/data/compile.lock`）；确认无任务后删除锁文件：`rm /c/v_data/easytier_build/compile.lock` |
| cargo 拉取依赖超时/离线报找不到 crate | mini 依赖已内置镜像缓存，正常离线；若源码升级引入新依赖，联网跑一次补齐缓存（gh-proxy 已配置加速） |
| `error: can't find crate for core` | 工具链异常，检查镜像是否完整导入（`rustup toolchain list` 应有 1.95） |
| 磁盘满 | 虚拟机磁盘用 `df -h` 查看；清理旧的 docker 容器/镜像层 `docker system prune` |
| 编译卡住不动 | 正常，链接阶段可达 5-10 分钟无输出；另开 SSH 会话 `docker ps` 确认容器在跑、`top` 确认 CPU 占用 |

## 五、脚本清单

镜像内置（`/build-all.sh`、`/build.sh`、`/build-mini.sh`，随镜像分发，丢失镜像也不会丢脚本）：

| 脚本 | 用途 |
|---|---|
| `/build-all.sh` | 一键编译入口，参数 `all\|mips\|mipsel\|armv7`，不传参数打印帮助 |
| `/build.sh` | 编译 core+cli（no-UPX + strip），用法 `/build.sh <target>` |
| `/build-mini.sh` | 编译 mini，用法 `/build-mini.sh <mips\|mipsel\|armv7>`（内部调用源码树 `build-mips.sh`） |

宿主机 `G:\Docker_Toolbox\v_data\easytier_build\` 留有同名副本（`build.sh`、
`build-mini.sh`、`build-all.sh`）供修改后重新装进镜像；`easytier-src.tar.gz`
为每次编译前重新打包的源码。

`/build.sh` 内容（与镜像内置版本一致）：

```bash
#!/bin/bash
# 在容器内编译 easytier 的 MIPS / ARMV7 目标，配方与 CI core.yml 一致
# 注：不做 UPX 加壳（MIPS 路由器内核与 UPX stub 不兼容，实测段错误），改用工具链 strip
# 用法: build.sh <mips-unknown-linux-musl|mipsel-unknown-linux-musl|armv7-unknown-linux-musleabihf>
set -euxo pipefail

TARGET="$1"

case "$TARGET" in
  mips-unknown-linux-musl)        T_MUSL="mips-unknown-linux-muslsf"; SHORT="mips" ;;
  mipsel-unknown-linux-musl)      T_MUSL="mipsel-unknown-linux-muslsf"; SHORT="mipsel" ;;
  armv7-unknown-linux-musleabihf) T_MUSL="armv7-unknown-linux-musleabihf"; SHORT="armv7" ;;
  *) echo "unsupported target: $TARGET" >&2; exit 1 ;;
esac

mkdir -p /work && cd /work
tar -xzf /data/easytier-src.tar.gz
ln -sfn /opt/musl_gcc /work/EasyTier/musl_gcc
cd /work/EasyTier

export RUSTC_BOOTSTRAP=1
# bindgen 需要 musl 目标 sysroot（与 CI 的 BINDGEN_EXTRA_CLANG_ARGS 一致）
export BINDGEN_EXTRA_CLANG_ARGS="--sysroot=/opt/musl_gcc/$T_MUSL/$T_MUSL/sysroot"
# armv7 目标需显式指定交叉链接器（rustc 默认会误用宿主链接器）
TARGET_UPPER=$(echo "$TARGET" | tr 'a-z-' 'A-Z_')
export CARGO_TARGET_${TARGET_UPPER}_LINKER="$T_MUSL-gcc"
cargo build -r --target "$TARGET" -Z build-std=std,panic_abort --package=easytier --features=jemalloc

BIN_DIR="target/$TARGET/release"
STRIP="/opt/musl_gcc/$T_MUSL/bin/${T_MUSL}-strip"

# 从工作区 Cargo.toml 提取版本号，产物命名 easytier-core/cli-<架构>-<版本>
VER=$(sed -n 's/^version *= *"\([^"]*\)"/\1/p' /work/EasyTier/easytier/Cargo.toml | head -1 | tr -d '\r')

OUT="/data/out/$TARGET"
mkdir -p "$OUT"
for BIN in "$BIN_DIR/easytier-core" "$BIN_DIR/easytier-cli"; do
  if [[ -f "$BIN" ]]; then
    "$STRIP" "$BIN"
    if [[ -n "$VER" ]]; then
      BASENAME=$(basename "$BIN")
      cp -a "$BIN" "$OUT/${BASENAME}-${SHORT}-${VER}"
    else
      cp -a "$BIN" "$OUT/"
    fi
  fi
done
ls -lh "$OUT"
```

## 六、镜像的导出与迁移

把编译环境打包带走（镜像约 4.6GB，含全部 mini 依赖缓存，支持离线编译）：

```bash
docker save easytier-cross-builder:mipsamrv7 -o /c/v_data/easytier-builder.tar
```

在另一台机器导入后即可复现编译环境，无需重新安装 Rust/工具链。

## 七、镜像内容速查

| 组件 | 位置/版本 |
|---|---|
| Rust 工具链 | 1.95（rustup 默认，含 rust-src 支持 -Z build-std） |
| musl 交叉工具链 | `/opt/musl_gcc/mips-unknown-linux-muslsf`、`/opt/musl_gcc/mipsel-unknown-linux-muslsf`（含 libgcc 兼容补丁）、`/opt/musl_gcc/armv7-unknown-linux-musleabihf`，strip 就在这里面；rust target 均已通过 rustup 安装 |
| protoc | 3.35.1（/usr/local/bin/protoc，protobuf 代码生成必需） |
| libclang | bindgen 依赖 |
| cargo 依赖缓存 | `/usr/local/cargo/registry`（约 1.9GB，mini 三架构全量依赖）；mini 编译强制离线（build-mini.sh 内 `CARGO_NET_OFFLINE=true`） |
| git 加速 | `url.gh-proxy.com.insteadOf github.com` 已配置 |
| apt 源 | 已处理密钥问题（trusted=yes），可正常 apt-get install |
