# 架构与开发手册

PortMate 面向能手填地址和端口的游戏。房主选本机游戏进程，私发邀请。好友在自己电脑启动 PortMate，在游戏中连接客机界面显示的地址，默认是 `127.0.0.1:7777`。不需要注册或租用中继。实际地址取决于游戏和客机设置。

## 一次连接经过哪些文件

| 环节 | 代码入口和职责 |
|---|---|
| 桌面 | `desktop/PortMate.cs` 解包并运行 Go 核心，通过标准输入输出逐行交换 JSON。`desktop/Art.cs` 提供界面绘制。 |
| 控制 | `main.go` 的 app.run 处理 scan、before、host、join、probe、limit、status、stop 等操作。另有本机浏览器入口 `index.html`。 |
| 检测 | `ports_windows.go` 比对 IPv4 端口表、进程和启动时间。`address_windows.go` 生成一一对应的 ips 与 ipLabels，监听只用原始地址。 |
| 联机网卡 | `route_windows.go` 在 IPv6 监听和拨号时设置并读回 IPV6_UNICAST_IF。network 和 scan 返回 adapters 与 route，select 接收 Route（0 为系统默认）。切换清空检测结果，检测和会话期间禁止切换。房主另校验地址归属。邀请格式不变。 |
| 网络检测 | `reachability.go` 的 network 读取本机地址，ipv6check 手动异步尝试固定 IPv6 的 TCP 连接。status 返回 publicIPv6、checking、outbound、advice 和会话 reach。scan 另返回 hostHint。通用检测结果不参与准入。 |
| 会话 | `room.go` 创建邀请、监听 IPv6 TCP、验证身份和游戏端口归属、探测、转发。`main.go` 监控端口与四小时到期。 |
| 传输 | 默认 TLS 1.3。实验性明文见 `compat.go`。UDP 经 `datagram.go` 封装，保留数据报边界。 |
| 观测 | `diagnostics.go` 记录阶段、耗时、接口与握手字节。`traffic.go` 汇总外网收发、速率和阈值提醒。 |
| 防火墙 | `desktop/RoomFirewall.ps1` 随桌面应用嵌入，获授权后按本场监听建立临时规则。浏览器版没有该助手。 |

邀请使用 PM4- 或 PX4- 前缀，后接无填充 URL 安全 Base64。解码共 83 字节，依次为地址与端口 18 字节、指纹 32 字节、密钥 32 字节、标志 1 字节。最低位表示 UDP，下一位表示明文。**邀请码含密钥**，测试只用临时生成的样本。

## 本机验证

Windows x64、Go 1.24 或更高、.NET Framework 4.8 及其 C# 编译器。用普通权限 PowerShell 7 在仓库根目录执行。独立 worktree 不会复制被忽略的 go 目录，可使用 PATH 里的 Go 或把已有工具链的 bin 加入本次终端 PATH。

```powershell
if (Test-Path .\go\bin\go.exe) {
    $env:Path = "$(Resolve-Path .\go\bin)" + [IO.Path]::PathSeparator + $env:Path
}
$env:GOCACHE = Join-Path $PWD '.cache'
$env:CGO_ENABLED = '0'
go test -count=1 -timeout 60s -v .
go vet .
.\desktop\RoomFirewall.Tests.ps1
.\desktop\build.cmd
Get-FileHash .\dist\PortMate.exe -Algorithm SHA256
```

逐项检查退出码。测试需要 IPv6 回环和 Windows 端口表读取权限，握手超时用例约 15 秒。模拟脚本拒绝管理员运行。构建产物为 `dist/PortMate.exe`，不要误发 `engine.exe`。从项目根目录运行桌面程序的 `--preview` 参数可在 dist 生成界面预览，分享前检查是否包含本机信息。

## 多模型并行

从同一已提交基线分出工作目录。以下示例在主仓库运行，分支名和目录每个任务只创建一次。

```powershell
git worktree add -b fix/diagnostics ../PortMate-diag main
git worktree add -b feature/ui ../PortMate-ui main
git worktree list
```

给不同模型分别打开对应目录。合并者在干净的主工作区先看 `git diff main...fix/diagnostics`，审核后可用 `git cherry-pick <选定的提交号>` 按依赖顺序整合，逐项复测。发生冲突先确认双方意图，必要时用 `git cherry-pick --abort` 退出本次操作。

## 回退

- **仅对照旧版本**　运行 `git worktree add --detach ../PortMate-compare 1def1ec`。新目录可单独构建，不动当前工作区。要对比公开 v0.4，另选空目录并使用 `5e64c29`。
- **撤销已合入的单个普通提交**　在干净的目标分支用 `git show <提交号>` 核查，确认后运行 `git revert <提交号>` 创建反向提交，复测。多个相互依赖的提交按从新到旧处理。冲突无法安全解决时用 `git revert --abort`。尖括号内容需替换。
- **从聊天模型收回补丁**　在基于交接版本的新分支上先执行 `git apply --check change.patch`，通过后再用 `git apply change.patch`，审查差异并测试。ZIP 不含 .git，回退历史在原仓库中。

更多背景见 [技术决策](DECISIONS.md) 和 [版本记录](../CHANGELOG.md)。
