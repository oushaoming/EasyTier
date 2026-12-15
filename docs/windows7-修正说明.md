# Windows 7 支持说明（编译环境修正）

> **最终结论：源码零修改。** EasyTier 2.7.1 官方源码已支持 Win7
> 多次运行（2.6.4 不支持，需手动清理注册表残留虚拟网卡）。
> 在 Win7 上运行自编版本，仅需解决**编译环境**层面的两个加载错误。

## 一、结论速览

| 项目 | 状态 |
|---|---|
| 源码修改 | **无**（与上游 2.7.1 一致） |
| 编译目标 | `x86_64-win7-windows-gnu`（必需，见修复 1） |
| combase 改绑 | 必需，脚本已内置（见修复 2） |
| 单实例多次运行 | ✅ 官方 2.7.1 源码原生支持 |
| 双实例（双虚拟网卡） | ❌ Win7 不支持（wintun legacy 路径限制，见附录） |

## 二、编译环境修复（共 2 项，均在 build-win.sh 内置）

### 修复 1：core 启动报"无法定位程序输入点 GetSystemTimePreciseAsFileTime"

**现象**：`easytier-core-win-x64-2.7.1.exe` 在 Win7 上双击运行报：

```
无法定位程序输入点 GetSystemTimePreciseAsFileTime 于动态链接库 KERNEL32.dll 上。
```

**根因**：常规 `x86_64-pc-windows-gnu` 目标的 std 静态导入
`GetSystemTimePreciseAsFileTime`（Win8+ 才有）。

**修复**：编译目标改用 rustc 1.95 官方内置的 Win7 vendor 目标
**`x86_64-win7-windows-gnu`**（tier-3，无预编译 std，需
`-Z build-std=std,panic_abort` + rust-src）。std 在 vendor=win7 时
自动启用兼容层：`GetSystemTimePreciseAsFileTime` 回退为
`GetSystemTimeAsFileTime`、`WaitOnAddress`/`WakeByAddress*` 运行时
动态加载、线程停靠用 SRWLock。已用 objdump 核对导入表确认
**零 Win8+ 静态导入**。

### 修复 2：cli 启动报"计算机中丢失 combase.dll"

**现象**：`easytier-cli-win-x64-2.7.1.exe` 在 Win7 上运行报：

```
无法启动此程序，因为计算机中丢失 combase.dll。尝试重新安装该程序以解决此问题。
```

**根因**：windows-core/windows-sys 把 `CoTaskMem*`、
`CoCreateFreeThreadedMarshaler` 静态绑定到 combase.dll（Win8+ 才有）。

**修复**：编译脚本将这些 API 的链接绑定改到 **ole32.dll**
（XP+ 全版本存在，API 兼容）。注意 `CoIncrementMTAUsage`/
`RoGetAgileReference` 是 combase 专属（Win8+），不能改绑——当前
easytier 未引用它们，无静态导入，安全。

## 三、其他编译要点（build-win.sh 已内置）

1. **配方**与 CI core.yml 的 windows 分支对齐：`--features=mimalloc`
   （Windows 不用 jemalloc）+ thin LTO（4GB 编译机内存限制）。
2. **bindgen**（kcp-sys）：`BINDGEN_EXTRA_CLANG_ARGS` 注入
   `/usr/lib/gcc/x86_64-w64-mingw32/*/include`（`mm_malloc.h` 等 gcc 头）。
3. **链接库路径注入**（旧版 windows-targets 未输出搜索路径）：
   - `easytier/third_party/x86_64/Packet.lib` → `libPacket.a`（-lPacket）
   - `windows_x86_64_gnu-0.48.5/lib/libwindows.0.48.5.a` → 0.52.6 目录
4. `thunk-rs`（msvc 专用 Win7 垫层）在 gnu 目标自动跳过；mingw 直连
   Win7 自带的 msvcrt.dll，配合 std 的 vendor=win7 兼容层，无需 thunk。
5. 产物运行时需与 `wintun.dll` / `Packet.dll` / `WinDivert64.sys`
   同目录（已随产物一并提供）。

## 四、编译与产物

```bash
docker run --rm --security-opt seccomp=unconfined \
  -v /c/v_data/easytier_build:/data easytier-cross-builder:win64 /build-win.sh
```

- 产物输出 `/data/out-win/x86_64/`：
  `easytier-core-win-x64-<版本>.exe`、`easytier-cli-win-x64-<版本>.exe`
  + wintun.dll / Packet.dll / WinDivert64.sys
- 导入表终验：两个 exe 均无 combase.dll，全部为 Win7 时代 DLL
  （kernel32 / advapi32 / ntdll / ws2_32 / ole32 / oleaut32 / msvcrt /
  iphlpapi / bcrypt / crypt32 / wintrust / rpcrt4 / shell32 / packet.dll）

## 五、验证记录

- Win7 SP1 x64 实测：自编 core/cli 可正常运行（多次启动/退出正常）
- 官方预编译 2.7.1 在 Win7 上同样支持多次运行（对比：2.6.4 稳定版
  只能运行一次，再次运行报 `ERROR_NOT_FOUND (0x80070490)`，需手动
  清理注册表中 easytier 相关虚拟网卡残留）

## 附录 A：曾实现后回退的源码修复（历史记录）

以下源码修复曾在本地实现并提交（1a5a6509），后**全部回退**：

1. **防火墙规则 Remove 容错**（windows.rs 两处）：Win7 上
   `INetFwRules::Remove` 移除不存在的规则返回 `ERROR_NOT_FOUND`，
   忽略之。上游 2.7.1 已无此问题（该 WARN 仅污染日志，不致命）。
2. **wintun 残留适配器清理**（tun_name.rs `delete_stale_wintun_adapter`
   + virtual_nic.rs 启动/退出调用点）：删除残留适配器保证干净装载。
   上游 2.7.1 已原生修复二次启动问题，无需此修复。
   ⚠️ 实测发现该清理与 wintun legacy "每次新建 devnode" 路径存在
   时序竞态（删除后立即创建可能报 `Failed to create adapter`），
   这也是回退的原因之一。
3. **tun-easytier fork 补丁**（Win7 按名复用适配器，解决双实例互删）：
   实测仍无法稳定双实例共存（见附录 B），已回退。

## 附录 B：Win7 双实例（双虚拟网卡）为什么不可行

现象：两个实例（不同 `--dev-name`、不同虚拟网）先后启动后，两块
虚拟网卡轮番出现/消失；Win10 正常，Win7 单实例正常。

根因链（wintun 0.14.1 官方源码确认）：

1. tun-easytier（rust-tun fork）在 legacy 系统（不支持 requested
   GUID）上每次 `tun::create` 都新建全新 devnode，不复用同名网卡；
2. wintun.dll 每次 `WintunCreateAdapter` 后异步排队孤儿设备清理
   （属主进程死亡即删），频繁创建/删除时与另一实例的活动网卡
   产生交互，导致活动网卡被搅乱；
3. EasyTier 检测到网卡消失后重启实例重建 → 两实例互相触发循环。

曾尝试本地 fork 补丁让 Win7 按名复用适配器，实测仍无法稳定共存。
**结论：Win7 上如需接入多个虚拟网，合并为一个实例（单实例 +
子网代理），或仅保留一个带 TUN 的实例。**
