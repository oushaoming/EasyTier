# Windows 7 问题修正说明

> 现象：easytier-core（Windows 版）在本机只能正常运行一次；再次运行时
> Tun 网卡配置失败导致实例退出，必须手动清理注册表中的虚拟网卡后才能恢复。

## 一、故障现象

第二次启动的日志（关键部分）：

```
WARN  CORE: Failed to configure Windows Firewall for interface et-net1
      ... error=找不到元素。 (0x80070490)
INFO  CORE::INSTANCE: [uuid] tun device ready dev="et-net1"
ERROR CORE: instance [uuid] stopped error=Not found
ERROR CORE: error=some instances stopped with errors
INFO  CORE: Stopping easytier...
```

`0x80070490` = `ERROR_NOT_FOUND`（找不到元素），Windows 网络与防火墙
COM/IP Helper API 的标准错误码。

## 二、根因分析

### 根因 1（告警，非致命）：防火墙规则 Remove 在 Win7 上的兼容性缺陷

`easytier/src/arch/windows.rs` 中两处添加防火墙规则的代码（进程级
`do_add_self_to_firewall_allowlist` 与网卡级 `add_protocol_firewall_rules`）
在添加规则前先执行：

```rust
rules.Remove(&name)?; // 先移除同名旧规则
rules.Add(&rule)?;
```

**Windows 10+** 上 `INetFwRules::Remove` 移除不存在的规则会静默成功；
**Windows 7** 上返回 `0x80070490 (ERROR_NOT_FOUND)`，被 `?` 直接抛出。
因此每次冷启动（规则还没建过）都会打这条 WARN。它只是告警不致命，
但暴露了 Win7 兼容缺陷，且污染日志、误导排障。

### 根因 2（致命）：wintun 虚拟网卡残留

时序还原：

1. **首次运行**：创建 wintun 适配器 `et-net1` → 正常运行 → 退出时**不删除适配器**
   （wintun 适配器独立于进程存活，设备与注册表条目残留）。
2. **二次运行**：wintun 能按名字打开旧适配器（所以有 `tun device ready`），
   但适配器的 LUID/GUID/注册表状态是上一轮进程留下的陈旧数据；
   随后的网卡配置步骤（link_up / remove_ip / add_ip，经 Windows IP Helper
   与注册表操作）撞上旧状态，返回同类 `ERROR_NOT_FOUND`，实例即终止。

这解释了为什么"清理注册表中的虚拟网卡"（删除残留适配器）后就恢复——
相当于回到首次运行的干净状态。

## 三、修复内容（共 3 项，均已实现）

### 修复 1：防火墙 Remove 容错

**文件**：`easytier/src/arch/windows.rs`（两处）

```rust
if let Err(error) = unsafe { rules.Remove(&name) } {
    // Win7 上移除不存在的规则返回 ERROR_NOT_FOUND (0x80070490)，忽略之
    if error.code() != HRESULT::from_win32(ERROR_NOT_FOUND) {
        return Err(error.into());
    }
}
rules.Add(&rule)?;
```

### 修复 2：新增 wintun 适配器清理函数

**文件**：`easytier/src/arch/windows/tun_name.rs` 新增
`delete_stale_wintun_adapter(name: &str, force_close: bool)`

实现：运行时动态加载 `wintun.dll`（与 rust-tun 使用同一 DLL，搜索顺序
为 exe 目录 / PATH），依次调用 `WintunOpenAdapterW`（不存在同名适配器则
直接返回成功）、`WintunCloseAdapterW`、`WintunDeleteAdapterW`。
`force_close=false` 用于启动时（不强行断开他人会话），
`true` 用于退出时（强杀自己的会话后删除）。

### 修复 3：两个清理调用点

**文件**：`easytier/src/instance/virtual_nic.rs`

| 时机 | 位置 | 参数 |
|---|---|---|
| **启动时** | `create_tun()` 中 `reserve_tun_name` 成功后（名字锁已保证无其他实例占用同名） | `force_close=false`，失败仅告警并继续（rust-tun 会尝试复用/重建） |
| **退出时** | `shutdown()` 中 forwarding 任务全部结束后 | `force_close=true`，尽力而为 |

启动清理是主修复：即使进程被强杀（无优雅退出），下一次启动也会先清掉
残留适配器，保证从干净设备状态开始。

## 四、影响面与验证方法

- 仅影响 `target_os = "windows"` 编译路径，其他平台零改动。
- 修复后预期行为：连续反复运行/退出不再需要手动清理注册表；
  防火墙 WARN 不再误报；每次运行创建全新适配器、退出时删除
  （系统托盘/设备管理器中不再残留"et-net1"）。
- **验证步骤**：在 Win7 上连续运行两次 core（中间正常 Ctrl-C/杀进程均可），
  第二次应能正常建网；再检查注册表/设备管理器无残留虚拟网卡。

## 五、当前状态

- ✅ 代码修复已完成，保留在工作区未提交
- ⏸ Windows exe 编译本轮跳过（构建环境资源限制），下次构建
  Windows 版本时自动包含以上修复（见《easytier-mips-builder 编译操作手册》
  中 Windows 交叉编译章节的扩展说明，或改用官方 Windows CI 流程）
