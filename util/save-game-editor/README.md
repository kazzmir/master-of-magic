# Master of Magic DOS Save Editor

Open [`index.html`](index.html) in a current browser. No build, server, game assets, or ReMoM installation are needed. Nothing is uploaded.

1. Choose **Open save** and select an uncompressed, 123,300-byte DOS `SAVE*.GAM` file.
2. Edit a record and click **Apply** in that section. Use **Undo** or **Redo** to step through applied changes.
3. Click **Download .GAM**. The editor downloads a separate file, with `-edited.GAM` appended to the original stem.
4. In the DOS game, first create a regular save in the slot you want to use. Quit the game, back up that slot, then copy the downloaded file over it using its exact name (for example, `SAVE3.GAM`). Start the game and load that slot. Using an existing slot avoids having to edit `MAGIC.SET` to mark the slot as occupied.

## What you can edit

- **World map:** Arcanus and Myrror, with city and stack markers that link to their editors. Select a tile by clicking or using the arrow keys. Repaint ordinary land, change resources, or toggle corruption. Terrain painting updates the affected movement costs but does not generate neighboring transition art. It does not reshape the coast, alter rivers or nodes, or rebuild landmasses, road connections, or land/sea connectivity tables.
- **Wizards:** Names, banners, gold, mana, fame, remaining casting skill, spellbooks, and retorts. Editing spellbooks does not change the spell library.
- **Cities:** Names, population, growth progress, farmers, and building states. Building states include *Replaced* (superseded by an upgrade) and *Sold / destroyed*. Adding the building currently under construction switches production to Trade Goods. The game recalculates other city yields. The editor does not enforce building prerequisites or change ownership.
- **Armies:** Move an entire stack to a new coordinate or plane, or edit a unit’s experience, damage, and remaining movement. Relocating clears orders and rejects hostile destinations and merges above nine units. Match land to land or water to water; relocation is not a pathfinder and does not check each unit’s transport requirements.
- **Active heroes:** Rename hired heroes with a linked unit, and edit their experience, casting skill, and abilities. Equipment, dead heroes, and recruitment are not edited here.

Edits patch fields in a copy of the input rather than serializing the entire game. Untouched bytes, including unused records and padding, are preserved. Names use DOS code page 437. Compressed saves, older short layouts, and saves from other editions are not supported.

## Tests

From the repository root:

```sh
node --test util/save-game-editor/save.test.js
```

The tests use the existing DOS save fixture under `game/magic/load/files/`. ReMoM was consulted only as a format reference. The editor has no runtime dependency on it.
