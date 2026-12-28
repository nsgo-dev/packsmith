<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <img src=".github/banner/en-light.webp" alt="Packsmith: addon packs for WoW Forever, installed in one step" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://nsgo.dev/packsmith/"><img alt="Website" src="https://img.shields.io/badge/Website-nsgo.dev%2Fpacksmith-0969da"></a>
  <a href="https://nsgo.dev/packsmith/docs/"><img alt="Docs" src="https://img.shields.io/badge/docs-nsgo.dev%2Fpacksmith-0969da"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  An addon manager for World of Warcraft on macOS and Windows, built with <a href="https://github.com/nsgo-dev/nsgo">NSGo</a>. Pick a ready-made pack, install it in one step, and undo it if you change your mind.
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/home-en-dark.webp">
    <img src="docs/images/home-en-light.webp" alt="The Packs page, with the pack in use above the shelf of packs" width="820">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/library-en-dark.webp">
    <img src="docs/images/library-en-light.webp" alt="The library, showing action bar addons, three of them with updates" width="820">
  </picture>
</p>

## Features

- Install one of 18 ready-made packs in one step, or pick from a library of 224 addons.
- Look after Forever, Retail and every Classic version side by side, each with the files made for it.
- Switch packs, or add one to the addons you already use. Packsmith asks before turning off addons that clash, but checks only those it manages.
- Update everything at once, stay on a version, go back to an older one, or repair changed files.
- Undo the last change, and back up and restore the game's interface settings.
- Save your own addons as a pack and share it as a code or a file.
- Install while the game is open, then type `/reload`.
- Change the game's font to one of five free Chinese fonts or your own file.
- Use it in English or Simplified Chinese, in light or dark.

## Install

Download the universal macOS `.dmg` or the Windows x64 `-setup.exe` from [GitHub Releases](https://github.com/nsgo-dev/packsmith/releases).

To build from source with Go 1.27.5 or later, run this from the root of the repository:

```sh
go tool nsgo build -target macos_universal -sign -   # or windows_x64
```

The app is in `dist/releases/`. Packsmith is developed and tested on macOS. The Windows version builds but has not been run on Windows, and the packs have not been tried in the game yet.

## Getting started

1. Open Packsmith. If it does not find the game by itself, choose your `World of Warcraft` folder.
2. Open a pack on the **Packs** page and press **Install Pack**.
3. Start the game, or type `/reload` if it is already open. Packsmith says when a restart is needed instead.

The [documentation](https://nsgo.dev/packsmith/docs/) covers everything else, from sharing packs to proxies.

Packsmith does not host addons. It downloads them from their authors' GitHub releases, ElvUI from tukui.org, and BigFoot from its team's releases on Gitee. If one is missing or out of date, [open an issue](https://github.com/nsgo-dev/packsmith/issues) with a link to its repository.

## Development

```sh
go tool nsgo dev          # run the app and reload on changes
go tool nsgo test ./...   # run every test without opening a window
```

Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code and [AGENTS.md](AGENTS.md) for the working rules. To add an addon or a pack, follow [Changing the catalog](ARCHITECTURE.md#changing-the-catalog).

### Releasing

Set `version` in `nsgo.yaml` and move the [changelog fragments](changelog.d/README.md) into `CHANGELOG.md` under a heading such as `## [0.1.0] - YYYY-MM-DD`. Once the commit is on `main`, push the matching `vX.Y.Z` tag. The [release workflow](.github/workflows/release.yml) runs the tests and publishes a signed, notarized universal Mac disk image and an unsigned Windows x64 installer to GitHub Releases, with the signed `nsgo-update.yaml` through which installed copies update themselves.

## License

Packsmith is licensed under the [Apache License 2.0](LICENSE). Addons, their pictures in `internal/catalog/icons` and their logos in the pack artwork belong to their owners and are not covered by it.

Packsmith is a fan project. It is not affiliated with or endorsed by Blizzard Entertainment. World of Warcraft is a trademark of Blizzard Entertainment, Inc.
