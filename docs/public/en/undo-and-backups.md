---
title: Undo and settings backups
description: Take back a change to your addons, and back up, restore or copy the game's interface settings.
group: Using Packsmith
order: 8
---

## Undo the last change

1. Open **Settings** in the sidebar, then **History**.
2. Press **Undo…** beside the latest change.
3. Choose what goes back:

| Choice | What happens |
| --- | --- |
| **Addons Only** | Your addons are as they were before the change. |
| **Addons and Settings** | The interface settings go back too. You lose what you changed in the game since then, and the game has to be closed. |

Undo again to go back one more step. The last five changes are always kept. Older ones are dropped after 30 days, or sooner when the changes take up more than 2 GB.

These are not in the history:

- [The game's font](font.md), which you change back on its own page.
- Restored settings, for which a backup is made first.
- [Banned addons](troubleshooting.md#banned-addons) deleted for good, which cannot come back.

If Packsmith or the computer stops in the middle of a change, the next start puts everything back and says “An interrupted install was undone.”

## Back up your settings

Packsmith copies the game's settings, such as key bindings, macros and what your addons saved:

- before it changes addons,
- after you quit the game, if Packsmith is open,
- when you press **Back Up Now** under **Settings** › **Settings Backups**.

Your own backups stay until you delete them. Automatic ones are thinned out: all of the last day, then one a day for a week, then one a week for a month.

## Restore settings

1. Quit the game. It writes its settings as it closes and would overwrite the restored ones.
2. Under **Settings** › **Settings Backups**, press **Restore…** beside a backup.
3. Choose what to restore: **Everything**, **Key bindings**, **Macros**, **Interface layouts**, **One addon** or **One character**.
4. Press **Restore**.

The settings of now are backed up first. When you log in, the game may still load its own copy of key bindings, macros and layouts from the server.

## Copy settings to another character

1. Quit the game.
2. On the **Installed** page, press **Sync to Character**.
3. Choose the two characters, and whether key bindings and macros go along.
4. Press **Copy**.

Both characters must have logged in before. This replaces the addon settings of the second character. For addons with named profiles, you may still have to pick the profile in the game.

## Move settings to another computer

1. In the **More** (⋯) menu of a backup, choose **Save to File…**.
2. On the other computer, choose **Import Settings…** in the **More** (⋯) menu at the top of **Settings Backups**.
3. Restore the imported backup from the list.

The file leaves out settings of the computer itself, such as graphics.

:::caution
The file contains the names of your account and characters, so do not post it publicly. Import only files you made yourself: the game runs what is in them.
:::
