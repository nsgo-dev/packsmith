# Packsmith architecture

Packsmith is a desktop app built with [NSGo](https://github.com/nsgo-dev/nsgo). A built-in catalog says where authors publish their addons, `internal/setup` turns a choice into downloads, and `internal/client` puts them into the game as one step that can be undone. The window in `internal/app` only shows state and starts work.

## Code map

| Path | Responsibility |
| --- | --- |
| Root package | `main.go`, which opens the window |
| `internal/app` | The window: pages, dialogs, the menu and the model behind them |
| `internal/game` | The versions of the game: their folders, products, interface numbers and names in releases |
| `internal/catalog` | Addons, packs, unavailable addons and the list of banned folders, with their validation |
| `internal/source` | Finding and downloading releases on GitHub, tukui.org and Gitee |
| `internal/network` | The HTTP client: proxies, timeouts and the connection test |
| `internal/setup` | Checking releases, resolving required addons, downloading, and what switching packs turns on and off |
| `internal/client` | Everything that reads or changes the game folder |
| `internal/packs` | The player's own packs, and the codes and files that share them |
| `internal/look` | The logo and the rendered pack artwork |
| `locales` | The app's text and the Go code generated from it |
| `docs/public` | The player docs in English and Chinese, which [nsgo.dev/packsmith](https://nsgo.dev/packsmith/docs/) reads from `main` |
| `cmd` | Tools that refresh the release index, the addon pictures and the app icon |

## Boundaries

- **Only `internal/client` touches the game folder.** Whatever moves addons or settings goes through its journal, so a crash or an undo never leaves a mix of old and new files.
- **Addons are never redistributed.** The catalog and shared packs name addons; files always come from the author's release. BigFoot is the one exception: its team publishes a collection that includes other authors' addons, and Packsmith takes it whole from that team's own release.
- **Every version of the game is on its own.** Addons, releases and the state in `.packsmith` belong to one version, and an archive goes in only if a `.toc` file in it is made for that version. A file name or a `release.json` alone is not trusted.
- **The catalog is made for Forever.** For another version, an addon is on offer once it and all it requires had a release there, which the release index records. The packs follow from that.
- **Shared packs only name addons.** They hold no files, settings, local paths or anything read from the game folder, because they come from strangers.
- **The player's own folders are kept.** A folder Packsmith did not install is set aside when an addon replaces it, and never cleaned up.
- **Deleting a banned addon is final.** It skips the journal and removes every kept copy, because on Chinese servers even an unloaded one counts as a violation.
- **The font folder is shared with the player.** Files they put there come back with the built-in font, and only the glyph caches the game makes itself are deleted, once it is closed.
- **Settings change only while the game is closed.** The game writes its settings as it quits and would overwrite them. Addon folders may change while it runs.
- **Every folder in the game has one owner.** An addon that brings a folder of another one replaces that addon, after asking, because turning it off would leave two claims on the folder.
- **Downloads are verified by SHA-256.** GitHub lists the checksum. BigFoot lists an MD5, which only shows damage, and the SHA-256 is computed from the file. tukui.org lists none, so Packsmith computes it on the first read, which cannot prove that the server was right.
- **An invalid proxy fails requests.** Going out directly would expose traffic the player wanted to send through the proxy.
- **Signals belong to the engine's goroutine.** Workers do disk and network work elsewhere and post their results back.
- **Outside dependencies come in through `deps`.** The network, game discovery and storage folders are passed to `window`, so tests run the whole window without them.

## Core flows

**Installing.** The model adds the addons that the chosen ones require, checks stale releases and downloads to the cache. Archives with a banned folder are refused. What succeeded goes into the game as one change; the rest is reported.

**Changing the game folder.** New files are unpacked inside `.packsmith` first, on the same volume, so that putting them in place is only a series of renames. A record of those renames is written before the first one. At the next start, an unfinished change is taken back, and undo replays the record in reverse.

**Changing the font.** The game reads `Fonts` before its own archives, so one font goes there under every stock name its language uses. A record of its own, outside the journal, marks the change as unfinished until all files are in place, and the next start takes an unfinished one back.

**Checking for updates.** GitHub allows 60 anonymous API requests an hour, fewer than the catalog has addons. The app therefore starts from a release index built into it, one file for each version of the game, and asks for the newest tag, which does not count towards the limit. It reads the releases again only when the tag changed or the last look is a day old.

**Updating the app.** NSGo's updater reads the signed manifest of the latest GitHub release over the player's proxy and mirror. The key in `nsgo.yaml` belongs to the organization, and copies accept only what it signed, so replacing it cuts them off. A restart into the new version waits for a running change to the addons.

**Backing up settings.** Settings are copied before every change that moves files, and when the game quits. Automatic copies are thinned out over time; manual ones stay.

### Changing the catalog

1. Edit `internal/catalog/catalog.json`. Give every text in English and Simplified Chinese. For an author who publishes no `release.json`, `asset` is a pattern for the name of the file, and `assets` holds others by the version of the game, as in `"retail"`, for files named differently there. In the same way `versions` gives a pack another list of addons, as BigFoot lacks other things in each version. `always` in an unavailable addon shows its reason for every version of the game, not only for Forever.
2. For a new pack, draw a cover and a scene in light and dark in `assets/art`, and render them at twice their size into `internal/look/art`. Add it to the table in `docs/public/en/packs.md` and `docs/public/zh/packs.md`.
3. Refresh the release index and the addon pictures, then check the result against the real downloads. Run these from the root of the repository:

```sh
export GITHUB_TOKEN=$(gh auth token)
go run ./cmd/genindex          # or only some addons, by their ids
uv run cmd/genicons/genicons.py
go test -tags live -run 'TestLiveCatalog/^forever$/^questie$' ./internal/setup   # one addon in one version, by their ids
go test -tags live -run TestLivePacks ./internal/setup                           # every pack in every version
```

The token is needed because the catalog exceeds the anonymous limit. `genindex` downloads the archives that are new for the versions besides Forever, because some lack what their `release.json` says. `TestLiveCatalog` without ids downloads every addon, about 400 MB for each version.

## Data and state

| Where | What | Written by |
| --- | --- | --- |
| `Interface/AddOns` in the game folder | The addons in use | `internal/client` |
| `WTF` in the game folder | The game's settings | The game, and `internal/client` when restoring or copying |
| `Fonts` in the game folder | Fonts that replace the built-in ones, and the game's glyph caches | The game, the player and `internal/client` |
| `.packsmith` in the game folder | Managed addons, change records, replaced and disabled folders, settings backups, the font in use | `internal/client` |
| The app's data folder | The player's own packs | `internal/packs` |
| The app's cache folder | Downloaded archives | `internal/source` |
| NSGo's saved state | The game folders, the releases last read, the proxy, language and appearance | `internal/app` |

`.packsmith` sits inside the game folder because renames are atomic only within one volume. An older build refuses data written by a newer schema instead of guessing.

## Verification

- `go tool nsgo test ./...` drives the whole window against a fake release source and a temporary game folder.
- The tests of `internal/client` stop every kind of change before each step on disk and check what the next start recovers.
- Tests behind the `live` build tag use the network and run only on request.
- Nothing tests how addons behave inside the game, and the Windows build has not been run on Windows. Both need manual checks.
