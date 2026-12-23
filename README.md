<p align="center">
  <img src="assets/Icon.png" alt="" width="128">
</p>

<h1 align="center">Packsmith</h1>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  An addon manager for World of Warcraft Forever on macOS and Windows, built with <a href="https://github.com/nsgo-dev/nsgo">NSGo</a>. Pick a ready-made pack, install it in one step, and undo it if you change your mind.
</p>

<p align="center">
  <img src="docs/images/home-en.png" alt="The home page, with the pack in use, its updates and the shelf of packs" width="820">
</p>

<p align="center">
  <img src="docs/images/library-en.png" alt="The library, showing action bar addons" width="820">
</p>

## Features

- Install one of 17 ready-made packs in one step, or pick from a library of 223 addons.
- Switch packs, or add one to the addons you already use. Packsmith asks before turning off addons that clash.
- Update everything at once, stay on a version, go back to an older one, or repair changed files.
- Undo the last change, and back up and restore the game's interface settings.
- Save your own addons as a pack and share it as a code or a file.
- Install while the game is open, then type `/reload`.
- Use it in English or Simplified Chinese, in light or dark.

## Install

There is no release yet, so build Packsmith from source with Go 1.27.5 or later. From the root of the repository:

```sh
go tool nsgo build -target macos_universal   # or windows_x64
```

The app is in `dist/`. Packsmith is developed and tested on macOS. The Windows version builds but has not been run on Windows, and the packs have not been tried in the game yet.

## Getting started

1. Open Packsmith. If it does not find the game by itself, choose the `_forever_` folder.
2. Open a pack on the home page and press **Install Pack**.
3. Start the game, or type `/reload` if it is already open. Packsmith says when a restart is needed instead.

Packsmith does not host addons. It downloads them from their authors' GitHub releases, and ElvUI from tukui.org. If one is missing or out of date, [open an issue](https://github.com/nsgo-dev/packsmith/issues) with a link to its repository.

## Development

```sh
go tool nsgo dev          # run the app and reload on changes
go tool nsgo test ./...   # run every test without opening a window
```

Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code and [AGENTS.md](AGENTS.md) for the working rules. To add an addon or a pack, follow [Changing the catalog](ARCHITECTURE.md#changing-the-catalog).

## License

Packsmith is licensed under the [Apache License 2.0](LICENSE). Addons, their pictures in `internal/catalog/icons` and their logos in the pack artwork belong to their owners and are not covered by it.

Packsmith is a fan project. It is not affiliated with or endorsed by Blizzard Entertainment. World of Warcraft is a trademark of Blizzard Entertainment, Inc.
