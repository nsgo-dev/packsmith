---
title: 获取 Packsmith
description: 从源码构建 Packsmith。在正式版本发布之前，这是唯一的获取方式。
group: 开始使用
order: 2
---

目前还没有正式版本，需要自己构建应用。你会用到终端和几条命令。

## 构建

1. 安装 [Go](https://go.dev/dl/) 1.27.5 或更高版本，以及 [Git](https://git-scm.com/downloads)。
2. 下载源码：

   ```sh
   git clone https://github.com/nsgo-dev/packsmith.git
   cd packsmith
   ```

3. 构建适合你系统的应用：

   ```sh
   go tool nsgo build -target macos_universal   # Windows 上用 windows_x64
   ```

4. 打开 `dist/releases` 里的 `.dmg` 文件，把 Packsmith 拷贝到“应用程序”文件夹。Windows 的安装程序也在这个位置。

:::caution
Windows 版还从来没有在 Windows 上运行过。如果你试了，请[告诉我们](https://github.com/nsgo-dev/packsmith/issues)结果。
:::

## 获取更新的版本

在同一个文件夹里拉取改动，然后重新构建：

```sh
git pull
```

下一步：[安装第一个整合包](first-pack.md)。
