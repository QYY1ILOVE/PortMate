# PortMate 版本记录

## [v0.4.5 Alpha](https://github.com/QYY1ILOVE/PortMate/releases/tag/v0.4.5-alpha) · 代码 1923164

- 房主首次验证好友入站前，若 TLS 握手超时且同一网卡还有其他公网 IPv6，提示换地址重开房间。保留原有 TLS 和邀请格式。

## [v0.4.4 Alpha](https://github.com/QYY1ILOVE/PortMate/releases/tag/v0.4.4-alpha) · 代码 6def659

- 桌面和浏览器支持在「网络检测」指定联机网卡。默认自动，手动选择仅本次运行有效。检测到指定网卡断开时结束会话。沿用 v0.4 邀请协议。

## v0.4.3 Alpha · 开发版本 9b5e0d5

- 网络检测简化为公网 IPv6 地址、IPv6 出站连通性和一条建议。手动测试使用固定地址的 TCP 连接，避免域名解析和 TLS 握手干扰。保留邀请实测和默认游戏加密。

## v0.4.2 Alpha · 开发版本 fca0e7f

- 开房候选地址、手动 IPv6 出站测试和好友入站验证分开显示。客机没有全球单播地址或网站检测失败，仍可尝试邀请。
- 房间测试显示 TCP、握手、邀请与双向传输结果。浏览器加入后也自动测试。沿用 v0.4 邀请。

## v0.4.1 Alpha · 开发版本 1def1ec

- 房主地址列表显示网卡名和地址类型。同一网卡内优先普通地址，非首选项后移。保留手动选择。
- 仅改变候选地址的展示与排序，沿用 v0.4 邀请协议，不改系统 IPv6 设置。

## [v0.4 Alpha](https://github.com/QYY1ILOVE/PortMate/releases/tag/v0.4.0-alpha) · 5e64c29

- 房主可保存放行偏好，同次运行复用授权，按房间清理临时规则。
- 增加握手诊断、多长度回送、网卡与 IPv6 MTU 提示、流量统计与提醒。
- 默认 PM4- 加密，另提供双方单独确认的 PX4- 明文模式。旧版邀请需重新生成。

## [v0.3 Alpha](https://github.com/QYY1ILOVE/PortMate/releases/tag/v0.3.0-alpha) · ad9727f

增加认证连通测试、分阶段日志、临时入站助手和实验性 UDP 转发。部分网络已完成双机游戏实测。

## [v0.2 Alpha](https://github.com/QYY1ILOVE/PortMate/releases/tag/v0.2.0-alpha)

提供 Windows 单文件桌面向导、开房前后端口检测和邀请加入流程。
