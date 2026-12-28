<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <img src="../../.github/banner/zh-light.webp" alt="Packsmith：《魔兽世界：无限》插件整合包，一步装好" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://nsgo.dev/zh/packsmith/"><img alt="官网" src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-nsgo.dev%2Fpacksmith-0969da"></a>
  <a href="https://nsgo.dev/zh/packsmith/docs/"><img alt="文档" src="https://img.shields.io/badge/%E6%96%87%E6%A1%A3-nsgo.dev%2Fpacksmith-0969da"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  《魔兽世界》的插件盒子，支持 macOS 和 Windows，用 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 编写。选一个整合包，一次装好，不满意可以撤销。
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../images/home-zh-dark.webp">
    <img src="../images/home-zh-light.webp" alt="整合包页面：上方是正在使用的整合包，下方是整合包书架" width="820">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../images/library-zh-dark.webp">
    <img src="../images/library-zh-light.webp" alt="插件库里的动作条插件，其中三个有更新" width="820">
  </picture>
</p>

## 功能

- 一步装好 18 个现成整合包中的任意一个，也可以从 224 个插件里自己挑。
- 分别管理无限、正式服和各个怀旧服，每个版本都装适用于它的文件。
- 可以整套更换，也可以把一个包加到现有插件里。关闭有冲突的插件前会先问你，但只检查由它管理的插件。
- 一键更新全部插件，也可以停在某个版本、退回旧版本，或修复被改动过的文件。
- 撤销上一次改动，备份和恢复游戏的界面设置。
- 把自己的插件存成整合包，用一段代码或一个文件分享。
- 游戏开着也能装，装完输入 `/reload` 即可。
- 更换游戏字体：五款免费中文字体，或自己的字体文件。
- 支持英文和简体中文，浅色和深色外观。

## 安装

从 [GitHub Releases](https://github.com/nsgo-dev/packsmith/releases) 下载 macOS 通用版 `.dmg` 或 Windows x64 版 `-setup.exe`。

如需从源码构建，请使用 Go 1.27.5 或更高版本，在存储库根目录运行：

```sh
go tool nsgo build -target macos_universal -sign -   # or windows_x64
```

构建好的应用在 `dist/releases/` 里。Packsmith 在 macOS 上开发和测试。Windows 版可以构建，但还没有在 Windows 上运行过；整合包也还没有进游戏试用。

## 开始使用

1. 打开 Packsmith。如果它没有自动找到游戏，请选择 `World of Warcraft` 文件夹。
2. 在**整合包**页打开一个整合包，点**安装整套**。
3. 启动游戏；如果游戏已经开着，输入 `/reload`。需要重启游戏时，Packsmith 会提示。

其他内容，例如分享整合包和设置代理，见[文档](https://nsgo.dev/zh/packsmith/docs/)。

Packsmith 不存放任何插件，都从作者的 GitHub 发布页下载，ElvUI 从 tukui.org 下载，大脚从大脚团队的 Gitee 发布页下载。缺少某个插件，或者某个插件过期了，请[提交 issue](https://github.com/nsgo-dev/packsmith/issues) 并附上它的存储库链接。

## 开发

```sh
go tool nsgo dev          # run the app and reload on changes
go tool nsgo test ./...   # run every test without opening a window
```

改代码前先读 [ARCHITECTURE.md](../../ARCHITECTURE.md)，协作规则见 [AGENTS.md](../../AGENTS.md)。要添加插件或整合包，请按 [Changing the catalog](../../ARCHITECTURE.md#changing-the-catalog) 操作。

### 发版

设置 `nsgo.yaml` 的 `version`，将[变更记录片段](../../changelog.d/README.md)移入 `CHANGELOG.md` 对应版本的章节，标题格式如 `## [0.1.0] - YYYY-MM-DD`。提交进入 `main` 后，推送对应的 `vX.Y.Z` 标签。[发版工作流](../../.github/workflows/release.yml)会运行测试，将已签名并公证的 macOS 通用磁盘映像和未签名的 Windows x64 安装包发布到 GitHub Releases，并附上签名的 `nsgo-update.yaml`，已安装的 Packsmith 靠它更新自己。

## 许可证

Packsmith 使用 [Apache License 2.0](../../LICENSE) 许可证。插件本身、`internal/catalog/icons` 里的插件图标，以及整合包封面里的插件标志归各自的所有者所有，不在该许可证范围内。

Packsmith 是玩家自制的项目，与暴雪娱乐没有关联，也未获其认可。“魔兽世界”是 Blizzard Entertainment, Inc. 的商标。
