---
title: 获取 Packsmith
description: 下载 macOS 或 Windows 版 Packsmith，或从源码构建。
group: 开始使用
order: 2
---

打开 [GitHub Releases](https://github.com/nsgo-dev/packsmith/releases)，找到最新版本。

- **macOS** — 下载并打开以 `-macos-universal.dmg` 结尾的文件，将 Packsmith 拖到“应用程序”文件夹。Apple 芯片和 Intel 处理器的 Mac 使用同一个文件。
- **Windows x64** — 下载并运行以 `-windows-x64-setup.exe` 结尾的安装程序。该程序未签名。

## 构建

1. 安装 [Go](https://go.dev/dl/) 1.27.5 或更高版本，以及 [Git](https://git-scm.com/downloads)。
2. 下载源码：

   ```sh
   git clone https://github.com/nsgo-dev/packsmith.git
   cd packsmith
   ```

3. 构建适合你系统的应用：

   ```sh
   go tool nsgo build -target macos_universal -sign -   # Windows 上用 windows_x64
   ```

4. 打开 `dist/releases` 里的 `.dmg` 文件，把 Packsmith 拷贝到“应用程序”文件夹。Windows 的安装程序也在这个位置。

:::caution
Windows 版还从来没有在 Windows 上运行过。如果你试了，请[告诉我们](https://github.com/nsgo-dev/packsmith/issues)结果。
:::

## 获取更新的版本

Packsmith 每天查找一次自己的新版本，并显示改了什么。点**更新**，它会装好新版本并重新启动。想立即查找，在侧边栏打开**设置**，点 Packsmith 旁边的**检查更新**。每天的检查也可以在这里关闭。

0.1.0 和 0.2.0 还没有这个功能，请按上面的步骤下载并安装最新版本。如果你从源码构建，请在同一个文件夹里拉取改动，然后重新构建：

```sh
git pull
```

下一步：[安装第一个整合包](first-pack.md)。
