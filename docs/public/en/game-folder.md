---
title: What Packsmith changes on your computer
description: The game folders Packsmith touches, what the .packsmith folder is for, and how to stop using Packsmith.
group: Help
order: 12
---

## In the game folder

Packsmith only changes these folders inside the folder of the [version of the game](first-pack.md#several-versions-of-the-game) you chose, such as `_forever_`:

| Folder | What Packsmith does there |
| --- | --- |
| `Interface/AddOns` | Installs, updates and removes addons |
| `WTF` | Restores or copies settings, or removes those of an addon, when you ask for it |
| `Fonts` | Puts in the [font](font.md) you choose |
| `.packsmith` | Keeps what it needs to undo all this |

An addon you installed yourself is set aside, not deleted, the first time Packsmith replaces it.

## The .packsmith folder

It holds the list of addons Packsmith looks after, the addons you turned off, the replaced files, the history and the settings backups.

:::caution
Do not delete this folder by hand. You would lose the addons you turned off, all settings backups and the way to undo changes.
:::

**Settings** › **Game & Storage** shows its size as **Backups and originals**. Old changes and automatic backups are cleaned up [on their own](undo-and-backups.md).

A file that ends in `.packsmith` is something else: a [shared pack](own-packs.md#share-a-pack).

## Outside the game folder

Packsmith keeps your own packs, its settings and the downloaded files in its own folders. To free the space the downloads take, press **Clear** beside **Download cache** in **Settings**.

## Stop using Packsmith

The addons that are turned on stay in the game and work without Packsmith. Before you remove the app:

1. Turn on the addons you want to keep.
2. If you changed the font, [change it back](font.md#change-it-back).
3. Save settings backups you need [to a file](undo-and-backups.md#move-settings-to-another-computer).
