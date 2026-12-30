# Master of Magic DOS Save Editor

From the repository root, run:

```sh
go run ./util/save-game-editor
```

Open [http://127.0.0.1:8080](http://127.0.0.1:8080/) in your browser, or use the address printed by the command. If the port is in use, pass `-port 0` for an available port. The editor and all save operations are written in Go, with no external dependencies. It serves HTML and CSS plus a small browser input handler for Shift-hover. Click-to-select also works with JavaScript disabled. Save files go only to the Go process on your own machine. Edits are held in memory until you download them.

1. Choose **Open save** and select an uncompressed, 123,300-byte DOS `SAVE*.GAM` file.
2. Edit a record and click **Apply** before navigating away. Use **Undo** or **Redo** to step through applied changes.
3. Click **Download .GAM**. The editor downloads a separate file, with `-edited.GAM` appended to the original stem.
4. In the DOS game, first create a regular save in the slot you want to use. Quit the game, back up that slot, then copy the downloaded file over it using its exact name (for example, `SAVE3.GAM`). Start the game and load that slot. Using an existing slot avoids having to edit `MAGIC.SET` to mark the slot as occupied.

## What you can edit

In **Cities**, **Armies**, and **Heroes**, click a wizard’s button to see only their records. Neutral records have a **Neutral** button when present. Click a record to open it.

- **World map:** Arcanus and Myrror, with city and stack markers that link to their editors. Click **Arcanus** or **Myrror** to switch planes. Click a tile, hold Shift while moving the pointer over tiles, or enter coordinates in **Tile details**. A bright red outline marks the selected tile. Selection updates its panel without changing the map’s scroll position. Repaint ordinary land, change resources, or toggle corruption. Terrain painting updates the affected movement costs but does not generate neighboring transition art. It does not reshape the coast, alter rivers or nodes, or rebuild landmasses, road connections, or land/sea connectivity tables.
- **Wizards:** Names, banners, gold, mana, fame, remaining casting skill, spellbooks, and retorts. The **Spell library** lists all 214 spells by realm. Check or uncheck a spell and click **Apply spells**. Unchecked spells can be researched again; changing book counts alone does not change which spells are known.
- **Cities:** Names, population, growth progress, farmers, and building states. Building states include *Replaced* (superseded by an upgrade) and *Sold / destroyed*. Adding the building currently under construction switches production to Trade Goods. The game recalculates other city yields. The editor does not enforce building prerequisites or change ownership.
- **Armies:** Move an entire stack to a new coordinate or plane, or edit a unit’s experience, damage, and remaining movement. Relocating clears orders and rejects hostile destinations and merges above nine units. Match land to land or water to water; relocation is not a pathfinder and does not check each unit’s transport requirements.
- **Active heroes:** Rename hired heroes with a linked unit, and edit their experience, casting skill, and abilities. Equipment, dead heroes, and recruitment are not edited here.

Edits patch fields in a copy of the input rather than serializing the entire game. Untouched bytes, including unused records and padding, are preserved. Names use DOS code page 437. Compressed saves, older short layouts, and saves from other editions are not supported.

## Tests

From the repository root:

```sh
go test ./util/save-game-editor
```

The tests use the existing DOS save fixture under `game/magic/load/files/`. ReMoM was consulted only as a format reference. The editor has no runtime dependency on it.
