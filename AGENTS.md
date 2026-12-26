# Packsmith

Packsmith is a desktop addon manager for World of Warcraft, made for Forever first. Read [ARCHITECTURE.md](ARCHITECTURE.md) before coding.

## Principles

- Protect the player's files first. Keep the [boundaries](ARCHITECTURE.md#boundaries) of the game folder, and give every new kind of change a crash test and an undo.
- Try changes only on a temporary game folder, never on a real installation.
- Edit app text in both `locales/en.yaml` and `locales/zh-Hans.yaml`, then run `go tool nsgo i18n locales`. Never edit `catalog_gen.go`.
- Add a folder to the banned list only with the address and date of a notice or report.

## Working with the user

- Confirm before changing the format of `.packsmith`, shared packs or the catalog, because existing data must stay readable.
- Commit, push, tag and publish only when asked. A request to publish a named version covers its release commit, tag and pushes; preparing a release does not.
- When working around a bug in NSGo, link its issue beside the workaround.

## Verification

- Run the tests listed under [Development](README.md#development) and format Go code with `gofmt`.
- After changing the catalog, follow [Changing the catalog](ARCHITECTURE.md#changing-the-catalog).
- For documents alone, check format and links; no build is needed.

## Documentation

- Update a document only when a fact its reader needs changes, and repair what you touch instead of appending.
- Write only what code and comments cannot show: purpose, boundaries and reasons.
- Avoid labels and descriptions that restate a heading or value.
- Keep both READMEs under 16 KiB, `ARCHITECTURE.md` under 12 KiB and this file under 4 KiB. Trim before handing off.
- Keep `README.md` and `docs/readme/README.zh-CN.md` equivalent, and the player docs in `docs/public/en` and `docs/public/zh` the same page for page. Everything else, including code comments, is English.
- Name buttons and pages in the player docs as `locales/` does, and update them when the text or behavior they describe changes.
- Record user-visible changes as fragments in [changelog.d](changelog.d/README.md), never directly in `CHANGELOG.md`.
- Track planned work in GitHub Issues, not in roadmap files.
- Keep documents on the branch of the code they describe.
