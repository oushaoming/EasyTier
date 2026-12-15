# EasyTier 2.7.1 多平台自编版本发布说明

> 发布日期：2026-12-15
> 源码基线：上游 EasyTier 2.7.1（`0cb39719`）+ MIPS/ARMv7 编译支持
> 源码仓库：<https://github.com/oushaoming/EasyTier>（main 分支 `445f0e7e`）
> Win7 兼容细节见 `docs/windows7-修正说明.md`

## 一、发布内容总览

| 平台 | 包名 | 内容 |
|---|---|---|
| Windows x64 | `win-x64-musl.zip` | easytier-core / easytier-cli + 运行时文件 |
| MIPS（大端） | `mips-unknown-linux-musl.zip` | easytier-core / easytier-cli / easytier-mini |
| MIPSLE（小端） | `mipsel-unknown-linux-musl.zip` | easytier-core / easytier-cli / easytier-mini |
| ARMv7 | `armv7-unknown-linux-musleabihf.zip` | easytier-mini |

全部产物为 **musl 静态链接**（Linux 侧）或 **Win7 兼容 gnu 工具链**（Windows 侧），
无 glibc/ucrt 版本依赖，可直接部署到目标设备。

## 二、平台说明

### Windows x64（Win7 SP1 及以上 / Win10 / Win11 通用）

- 文件：`easytier-core-win-x64-2.7.1.exe`（24.6 MB）、
  `easytier-cli-win-x64-2.7.1.exe`（8.0 MB）
- 编译目标：**`x86_64-win7-windows-gnu`**（rustc 1.95 官方 Win7 vendor 目标，
  `-Z build-std` 从源码构建 std），mimalloc + thin LTO
- **运行时依赖**：`wintun.dll`、`Packet.dll`、`WinDivert64.sys`
  必须与 exe 同目录（已随包提供）
- **导入表校验**：objdump 核对确认零 Win8+ 静态导入（无 combase.dll 等），
  仅依赖 Win7 自带 DLL（kernel32 / advapi32 / ntdll / ws2_32 / ole32 /
  oleaut32 / msvcrt / iphlpapi / bcrypt / crypt32 / wintrust / rpcrt4 /
  shell32 / packet.dll）
- **Win7 兼容修复**（编译环境层，不涉及源码）：
  1. Win7 vendor 目标 + std 兼容层（规避 `GetSystemTimePreciseAsFileTime`
     等 Win8+ API 静态导入）
  2. combase→ole32 改绑（规避 `CoTaskMem*` 等 combase.dll 专属绑定）
- Win7 单实例多次运行正常（与官方 2.7.1 行为一致）

### MIPS / MIPSLE（嵌入式路由器等）

- 命名：大端为 `easytier-{core,cli,mini}-mips-2.7.1`；
  小端 core/cli 后缀为 `mipsls`、mini 后缀为 `mipsel`（二者等价，均为小端）
- 含 MIPS32 原子操作兼容修复（LL/SC 对齐），解决上游在 MIPS32 上的
  编译/运行问题
- mini 版本为裁剪功能面（`easytier-contrib/easytier-mini`），适合
  资源受限设备；core/cli 为完整功能

### ARMv7（hard-float）

- 仅提供 mini 版本（完整 core 因交叉编译机 4GB 内存限制未纳入，
  LTO 链接阶段会 OOM；如需可自行在更大内存环境编译）

## 三、与上游 2.7.1 的差异

**源码层**（保持最小差异）：

1. MIPS32 原子操作兼容修复 + ARMv7 交叉编译支持
   （`easytier-contrib/easytier-mini` 等，commit `1a5a6509` 保留部分）
2. Win7 相关源码修复**已全部回退**（commit `445f0e7e`）：官方 2.7.1
   已原生支持 Win7 多次运行（对比 2.6.4 需手动清理注册表残留网卡），
   无需本地补丁

**编译环境层**（`easytier-cross-builder:win64` 镜像内置脚本）：

1. 编译目标三元组改为 `x86_64-win7-windows-gnu`
2. windows-core/windows-sys 的 combase 绑定改绑 ole32
3. bindgen 头文件注入、Packet.lib/windows 导入库路径注入
4. thin LTO 替代 release 默认 fat LTO（4GB 编译机内存限制，功能一致）

## 四、已知限制

1. **Win7 不支持双实例（双虚拟网卡）**：两个实例（不同 `--dev-name`）
   会互相"闪断"对方网卡（wintun 0.14.1 legacy 路径限制，Win10+ 正常）。
   需要接入多个虚拟网时，建议合并为单实例 + 子网代理。
2. ARMv7 无完整 core 产物（见上文）。
3. Windows 版使用 thin LTO，体积略大于官方 CI 产物（功能一致）。

## 五、SHA256 校验和

```
# 发布包
19b732c3e5f8e2d3706c793d4cd31bfdfd43df15be80fca5a6e389ee24c768ea  armv7-unknown-linux-musleabihf.zip
ab69de9c8992e28a9fe0721a0f2c68ce5f9c893d2a9d2f8884ce5b33399b2287  mips-unknown-linux-musl.zip
17044b7c4e030975d01fd81e7f33269169a909e5d948ba0df08ca2dc30664ed4  mipsel-unknown-linux-musl.zip
2db34b3345e222c624b3f81aa8acdc43b9ad835a2f32f9761bd2f7d8bff5e02d  win-x64-musl.zip

# Windows 产物（win-x64-musl 内）
312e822d086d4471290df0f571e67c9ff5c1f442f027f58d8ed462ae0629f76a  easytier-cli-win-x64-2.7.1.exe
76122580af3a8ab4c02894be63af7852dbbd940afc9b20a14cd5c8db209c277b  easytier-core-win-x64-2.7.1.exe
c7c03a87eac7243ccbe331554624b18803010b740e311fc8cfddb573096eacac  Packet.dll
8da085332782708d8767bcace5327a6ec7283c17cfb85e40b03cd2323a90ddc2  WinDivert64.sys
e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce  wintun.dll
```

## 六、编译环境存档

编译镜像已存档至共享盘（`/c/v_data`），可随时恢复：

| 文件 | 大小 | 内容 |
|---|---|---|
| `easytier-cross-builder_win64.tar` | 8.4G | Windows x64 交叉编译镜像（含编译缓存） |
| `easytier-cross-builder_mipsamrv7.tar` | 4.3G | MIPS/MIPSLE/ARMv7 交叉编译镜像 |

恢复方式：`docker load -i <tar 文件>`（注意 VM 系统盘临时空间需 ≥ 镜像体积）。
