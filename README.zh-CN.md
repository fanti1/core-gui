<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.pt-BR.md">Português</a> ·
  <a href="README.es.md">Español</a> ·
  <a href="README.ru.md">Русский</a> ·
  <b>简体中文</b>
</p>

<p align="center">
  <img src="assets/icon.png" width="110" alt="CoreGUI">
</p>

<h1 align="center">CoreGUI</h1>

<p align="center">
  <b>让反恐精英 2（CS2）自动避开 Core 0。</b><br>
  免费、开源的 Process Lasso 替代工具，专为 CS2 打造。
</p>

<p align="center">
  <a href="https://github.com/fanti1/core-gui/releases/latest/download/coregui.exe">
    <img src="https://img.shields.io/badge/%E4%B8%8B%E8%BD%BD%20Windows%20%E7%89%88-2ed573?style=for-the-badge&logo=windows&logoColor=white" alt="下载 Windows 版" height="44">
  </a>
</p>

<p align="center">
  <a href="https://github.com/fanti1/core-gui/releases/latest">
    <img src="https://img.shields.io/github/v/release/fanti1/core-gui?style=flat-square&cacheSeconds=1800&label=%E7%89%88%E6%9C%AC&color=2ed573" alt="最新版本">
  </a>
  <a href="https://github.com/fanti1/core-gui/releases">
    <img src="https://img.shields.io/github/downloads/fanti1/core-gui/total?style=flat-square&cacheSeconds=1800&label=%E4%B8%8B%E8%BD%BD%E9%87%8F&color=2ed573" alt="下载量">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/%E8%AE%B8%E5%8F%AF%E8%AF%81-GPL--3.0-2ed573?style=flat-square" alt="GPL-3.0 许可证">
  </a>
</p>

<p align="center">
  <img src="assets/screenshot.png" width="396" alt="CoreGUI 窗口">
</p>

---

## 它能做什么？

Windows 的大部分后台工作都在处理器的第一个核心 **Core 0** 上进行。很多玩家会让 CS2 避开这个核心，
但手动操作需要**每次启动游戏**都打开任务管理器。

**CoreGUI 帮你自动完成。** 让它在时钟旁边（系统托盘）运行即可。每次打开 CS2，它都会让游戏避开
Core 0（或 Core 0 和 1），并使用其余所有核心。

## 使用方法

1. **[下载 `coregui.exe`](https://github.com/fanti1/core-gui/releases/latest/download/coregui.exe)** 并打开，无需安装。
2. 选择要移除的核心。不确定的话，保持 **Core 0** 即可。
3. 开始游戏。可以关闭窗口：CoreGUI 会在时钟旁的托盘中继续工作。

| 选项 | CS2 不再使用的部分 |
|---|---|
| **CPU 0** | 只有第一个*线程*，即 Core 0 的一半。1.0.0 版把它叫作"Core 0"。 |
| **Core 0** | 整个第一个*物理*核心。大多数处理器上是两个线程：CPU 0 和 CPU 1。 |
| **Core 0 和 1** | 前两个物理核心。 |

小方块代表处理器的各个线程，同一核心的线程靠在一起。**实心** = CS2 正在使用，**红色划线** = 已移除。
CS2 运行且设置已确认时，顶部的圆点会变成**绿色**。

**暂停** 后，在你继续之前 CoreGUI 不会改动 CS2。暂停或退出 CoreGUI 时，游戏会恢复之前的核心。
如果 CoreGUI 被强制结束，CS2 会一直少用这些核心，直到你关闭游戏。

开启 **开机自启**，每次开机时它都会自动启动（隐藏在托盘中）。

> **出现"Windows 已保护你的电脑"？** 尚未购买代码签名的新软件都会出现这个提示。
> 点击 **更多信息 → 仍要运行** 即可。本软件完全开源，每个版本都由 GitHub 公开编译
> （[如何验证](docs/TECHNICAL.md#check-it-yourself)）。

## 安全吗？

- **不碰游戏。** 从不读取或修改 CS2 的内存或文件。它只修改一个 Windows 设置，和你在
  **任务管理器 → 详细信息 → 右键 cs2.exe → 设置相关性** 中手动修改的完全一样。
- **不拖慢电脑。** 游戏时仅占用约 **0.01% 的单核 CPU** 和约 **13 MB 内存**。
- **保护隐私。** 不联网、无广告、不收集任何数据。
- **开源。** 任何人都可以查看代码。所有技术细节（精确到每一位）见
  [技术说明](docs/TECHNICAL.md)（英文）。

## 常见问题

**能让游戏更流畅吗？**
取决于你的电脑。很多玩家都在用这个设置，但效果因机器而异：请自行测试，选择最适合你的方式。

**怎么卸载？**
1. 关闭 *开机自启*。
2. 右键托盘图标，选择 **退出**。
3. 删除 `coregui.exe`。
4. 删除设置文件夹：按 **Win + R**，输入 `%APPDATA%` 并按回车，然后删除 `coregui` 文件夹。

在 Linux 上，第 4 步是删除 `~/.config/coregui`；如果保存过诊断信息，还要删除 `~/.cache/coregui`。

**它提示有其他程序撤销了更改，为什么？**
其他程序（通常是 Process Lasso）对 CS2 有自己的规则。请关闭那条规则，或退出其中一个程序。

**出了问题，怎么反馈？**
打开 **关于 → 复制诊断信息**，粘贴到 [新 issue](https://github.com/fanti1/core-gui/issues/new/choose) 中。
其中不含个人数据，发送前你可以先查看。

**支持 Linux 吗？**
支持。在 [发布页面](https://github.com/fanti1/core-gui/releases/latest) 下载 `coregui-linux-amd64`。
在 Linux 上它以托盘图标运行，选项相同。

**支持哪些语言？**
English、Português、Español、Русский、Українська、Deutsch、Français、Polski、Türkçe 和简体中文，
会自动使用你的系统语言。

## 免责声明

CoreGUI 是独立项目，**与 Valve 公司无关**。它只修改一个标准的 Windows 设置，从不接触游戏，但
**反作弊规则完全由 Valve 决定**，并可能随时变化。**使用风险由你自行承担。** 本软件按"原样"提供，
不附带任何担保。

## 许可证

Copyright (C) 2026 [fanti1](https://github.com/fanti1)。基于 [GNU GPL v3](LICENSE) 许可证发布。
你可以免费使用、研究、修改和分享 CoreGUI。分享修改后的版本时，必须保留原作者署名，
并以相同许可证继续开源。

---

<p align="center">
  <a href="docs/TECHNICAL.md">技术说明</a> ·
  <a href="https://github.com/fanti1/core-gui/releases">所有版本</a> ·
  作者 <a href="https://github.com/fanti1">fanti1</a>
</p>
