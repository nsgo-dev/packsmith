<p align="center">
  <img src="../../assets/Icon.png" alt="" width="128">
</p>

<h1 align="center">Packsmith</h1>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="../../LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  《魔兽世界：无限》的插件盒子，支持 macOS 和 Windows，用 <a href="https://github.com/nsgo-dev/nsgo">NSGo</a> 编写。选一个整合包，一次装好，不满意可以撤销。
</p>

<p align="center">
  <img src="../images/home-zh.png" alt="首页：正在使用的整合包、可用更新和整合包书架" width="820">
</p>

## 功能

- 17 个现成的整合包，覆盖升级、地下城、团队副本、坦克、治疗、战场、专业技能等；也可以从 223 个插件里自己挑。
- 可以整套换，也可以把一个包加到现有插件里。功能重复的插件会先问你再关闭，不会删除。
- 一键更新全部插件，也可以停在某个版本、退回旧版本，或修复文件被改动过的插件。
- 可以撤销上一次改动，备份和恢复游戏的界面设置。
- 把自己的插件存成整合包，用一段代码或一个文件分享。整合包只记录插件名单，不包含你的设置。
- 游戏开着也能装，装完输入 `/reload` 即可；需要重启游戏时会提示。
- 支持简体中文和英文，浅色和深色外观。

<p align="center">
  <img src="../images/library-zh.png" alt="插件库里的动作条插件" width="820">
</p>

## 当前状态

还没有正式发布，需要自己从源码构建。开发和测试都在 macOS 上进行；Windows 版可以构建，但还没有在 Windows 上运行过。每个整合包都实际下载并安装到测试目录里验证过，但还没有进游戏试用。

## 开始使用

1. 按下面的说明构建并打开 Packsmith。它会在常见位置查找游戏，找不到时请自己选择 `_forever_` 文件夹。
2. 在首页打开一个整合包，点“安装整套”。
3. 启动游戏；如果游戏已经开着，输入 `/reload`。

Packsmith 只会改动插件、你要求恢复的设置，以及游戏文件夹里它自己的 `.packsmith` 文件夹。

## 插件从哪里来

Packsmith 不存放任何插件，只记录下载地址，每个插件都从作者的 GitHub 发布页下载，ElvUI 从 tukui.org 下载。插件和应用里显示的插件图标都归各自的作者所有，遵循各自的许可证。

缺少某个插件，或者某个插件过期了？请[提交 issue](https://github.com/nsgo-dev/packsmith/issues) 并附上它的仓库链接。插件需要有支持《无限》的发布版本。

## 开发

需要 Go 1.27.5 或更高版本。

```sh
go tool nsgo dev                             # 运行应用，修改后自动重载
go tool nsgo test ./...                      # 运行全部测试，不打开窗口
go tool nsgo build -target macos_universal   # 或 windows_x64，结果在 dist/
```

整合包和插件列表在 `internal/catalog/catalog.json`。修改后更新版本索引和图标，再用真实下载检查整合包：

```sh
GITHUB_TOKEN=$(gh auth token) go run ./cmd/genindex
uv run cmd/genicons/genicons.py
go test -tags live -run TestLivePacks ./internal/setup
```

新的整合包还需要封面和横幅，浅色和深色各一张。源文件在 `assets/art`，渲染后的图片在 `internal/look/art`。应用图标由 `go run ./cmd/genicon` 从 `assets/logo.svg` 生成。

## 许可证

Packsmith 使用 [Apache License 2.0](../../LICENSE) 许可证。`internal/catalog/icons` 里的插件图标，以及整合包封面里的插件标志，归各自的所有者所有，不在该许可证范围内。

Packsmith 是玩家自制的项目，与暴雪娱乐没有关联，也未获其认可。“魔兽世界”是 Blizzard Entertainment, Inc. 的商标。
