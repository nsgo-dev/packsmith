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

## Features

- Install one of 17 packs, for leveling, dungeons, raids, tanking, healing, battlegrounds, professions and more, or pick from a library of 223 addons.
- Switch to another pack, or add one to the addons you already use. Packsmith asks before it turns off addons that do the same job, and deletes none of them.
- Update everything at once, stay on a version, go back to an older one, or repair an addon whose files changed.
- Undo the last change, and back up and restore the game's interface settings.
- Save your own addons as a pack and share it as a code or a file. A pack only names addons and carries no settings.
- Install while the game is open, then type `/reload`. Packsmith says when the game needs a restart instead.
- Use it in English or Simplified Chinese, in light or dark.

<p align="center">
  <img src="docs/images/library-en.png" alt="The library, showing action bar addons" width="820">
</p>

## Status

There is no release yet, so build Packsmith from source. It is developed and tested on macOS; the Windows version builds but has not been run on Windows. Every pack has been downloaded and installed into a test folder, but the packs have not been tried in the game.

## Getting started

1. Build and open Packsmith as described below. It finds the game in the usual folders; otherwise choose the `_forever_` folder yourself.
2. Open a pack on the home page and press Install Pack.
3. Start the game, or type `/reload` if it is already open.

Packsmith changes only addons, settings you ask it to restore, and its own `.packsmith` folder inside the game folder.

## Where addons come from

Packsmith does not host addons. It downloads each one from its author's GitHub releases, or from tukui.org for ElvUI, and the catalog only lists those addresses. Addons, and the small pictures of them in the app, belong to their authors and keep their own licenses.

An addon is missing or out of date? [Open an issue](https://github.com/nsgo-dev/packsmith/issues) with a link to its repository. It needs a release that supports WoW Forever.

## Development

Requires Go 1.27.5 or later.

```sh
go tool nsgo dev                             # run the app and reload on changes
go tool nsgo test ./...                      # run every test without opening a window
go tool nsgo build -target macos_universal   # or windows_x64; the result is in dist/
```

Packs and addons are in `internal/catalog/catalog.json`. After changing it, refresh the release index and the pictures, then check the packs against their real downloads:

```sh
GITHUB_TOKEN=$(gh auth token) go run ./cmd/genindex
uv run cmd/genicons/genicons.py
go test -tags live -run TestLivePacks ./internal/setup
```

A new pack also needs a cover and a scene, each in light and dark. The sources are in `assets/art` and the rendered pictures in `internal/look/art`. The app icon is drawn from `assets/logo.svg` by `go run ./cmd/genicon`.

## License

Packsmith is licensed under the [Apache License 2.0](LICENSE). The license does not cover the pictures of addons in `internal/catalog/icons`, or addon logos in the pack artwork, which belong to their owners.

Packsmith is a fan project. It is not affiliated with or endorsed by Blizzard Entertainment. World of Warcraft is a trademark of Blizzard Entertainment, Inc.
