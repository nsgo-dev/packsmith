---
title: Packsmith 会改动什么
description: Packsmith 会改动哪些游戏文件夹，.packsmith 文件夹有什么用，以及怎样停用 Packsmith。
group: 帮助
order: 12
---

## 游戏文件夹里

Packsmith 只改动你所选[游戏版本](first-pack.md#多个游戏版本)的文件夹（例如 `_forever_`）里的这些文件夹：

| 文件夹 | Packsmith 做什么 |
| --- | --- |
| `Interface/AddOns` | 安装、更新和移除插件 |
| `WTF` | 在你要求时恢复或复制设置，或者删除某个插件的设置 |
| `Fonts` | 放入你选择的[字体](font.md) |
| `.packsmith` | 保存撤销所需的一切 |

你自己安装的插件，在 Packsmith 第一次替换它时会另外存放，不会被删除。

## .packsmith 文件夹

里面有 Packsmith 管理的插件列表、你关闭的插件、被替换的文件、安装记录和设置备份。

:::caution
不要手动删除这个文件夹，否则你会失去已关闭的插件和所有设置备份，也无法再撤销改动。
:::

它的大小显示在**设置** › **游戏与存储**的**备份和原始文件**里。旧的改动和自动备份会[自动清理](undo-and-backups.md)。

以 `.packsmith` 结尾的文件是另一回事，那是[分享的整合包](own-packs.md#分享整合包)。

## 游戏文件夹之外

你自己的整合包、Packsmith 的设置和下载的文件，存放在 Packsmith 自己的文件夹里。想释放下载占用的空间，在**设置**里点**下载缓存**旁边的**清除**。

## 停用 Packsmith

已开启的插件会留在游戏里，没有 Packsmith 也能用。移除应用之前：

1. 开启想保留的插件。
2. 如果换过字体，先[换回来](font.md#换回来)。
3. 把需要的设置备份[保存为文件](undo-and-backups.md#把设置带到另一台电脑)。
