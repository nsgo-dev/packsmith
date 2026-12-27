---
title: Packs
description: The ready-made packs, how to switch between them or combine them, and what happens when addons clash.
group: Using Packsmith
order: 4
---

A pack is a set of addons that go together. The **Packs** page shows the ready-made ones and [your own](own-packs.md).

## The ready-made packs

| Pack | What it is for |
| --- | --- |
| Light | Quests on the map, action bars and nameplates |
| Full interface | A new look for the whole interface, with quests and boss timers |
| ElvUI | The best known full interface, with quests and boss timers |
| BigFoot | The Chinese all-in-one collection, with the raid frames, nameplates and more that it lacks |
| Enhanced default | The game's own interface, made better |
| Leveling | Quests, routes, rare monsters and gear on the way up |
| Dungeons | Boss timers, threat, a dungeon guide and a better group finder |
| Raids | Raid frames, boss timers, damage and loot |
| Tank | Threat on every nameplate, casts and boss timers |
| Healer | Raid frames, click casting, quick dispels and boss timers |
| Damage | Damage meter, cooldowns, procs and casts |
| Battlegrounds | Battleground timers and clearer enemies |
| Professions | Gathering routes, crafting queues and fishing |
| Gold | Auction prices, mail and selling the junk |
| Everyday | Sorted bags, mail, whispers and no chat spam |
| Immersion | Quests like a book, and a quieter screen |
| Collector | Rare monsters, mounts, recipes and looks |
| Controller | Play with a controller, quests included |

The packs have not been tried in the game yet. If one does not work well, please [open an issue](https://github.com/nsgo-dev/packsmith/issues).

The packs are put together for Forever. Under [another version of the game](first-pack.md#several-versions-of-the-game), a pack leaves out the addons that have no release for it and says how many. A pack that would lose more than half of its addons is not shown.

### BigFoot

BigFoot (大脚) is one large collection with addons of its own and of other authors. Packsmith downloads it from the [BigFoot team's releases on Gitee](https://gitee.com/bigfoot-wow), and installs, updates and removes it as a whole. What it holds differs with the version of the game.

The pack adds addons for what BigFoot lacks:

| Version of the game | Added |
| --- | --- |
| Forever | Cell for raid frames, Plater for nameplates, Skada for damage, GatherMate2 for herbs and ore |
| Retail | The same, and SilverDragon for rare monsters |
| Mists of Pandaria Classic, Anniversary, Classic Era | Grid2 for raid frames, Plater and GatherMate2 |
| Titan Reforged | BetterBlizzPlates for nameplates |

To install BigFoot alone, get it from the library.

It brings some addons that are in the library too, such as DBM. The game can hold only one copy, so Packsmith lists what BigFoot would replace and uninstalls it once you agree. Settings stay, and you can [undo](undo-and-backups.md#undo-the-last-change) it. The same happens the other way round: adding DBM on its own replaces all of BigFoot.

## Switch or combine

Once a pack is in use, the page of every other pack offers two buttons:

| Button | What it does |
| --- | --- |
| **Switch to This Pack** | Installs the pack and turns off the addons other packs brought. Addons you added one by one stay on, unless they clash. |
| **Add to Current** | Installs the pack next to what you use. A later switch keeps these addons. |

Under **Switching turns off**, the page shows which addons of the current pack go off. Turning off deletes nothing: the addon and its settings are there when you turn it on again.

## When addons clash

Some addons do the same job, such as two sets of action bars, and get in each other's way.

- **With a pack**, Packsmith lists the addons it would turn off and waits for your answer.
- **With a single addon**, you choose between **Turn Off** the old one and **Keep Both**.
- **If both bring the same folders**, as with [BigFoot](#bigfoot), one can only **Replace** the other. A pack that has both gets the larger one, and Packsmith tells you which stays out.
- **If both are on already**, the [checkup](troubleshooting.md#run-the-checkup) lists them under **Overlaps**.

Packsmith only knows the clashes noted in its library, and only between addons it manages. Let it [manage the ones you already had](first-pack.md#if-you-already-have-addons).
