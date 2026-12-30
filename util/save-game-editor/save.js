// Fixed-size DOS save records. Patch fields in a copy of the original file so
// spare slots, padding, and sections we don't understand survive unchanged.
(() => {
    "use strict";
    const SIZE = 123300, WIDTH = 60, HEIGHT = 40, AREA = WIDTH * HEIGHT;
    const OFF = {
        game: 2520, wizard: 2536, terrain: 9880, city: 35500, unit: 46900,
        resource: 79188, costs: 88788, flags: 117688,
    };
    const CP437 = "ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ";
    const XP = [0, 20, 60, 120, 200, 300, 450, 600, 1000];
    // Per-building gold upkeep and per-terrain costs from BUILDDAT / TERRSTAT.
    const UPKEEP = [0, 0, 0, 0, 2, 3, 4, 5, 1, 2, 5, 6, 1, 2, 4, 2, 1, 2, 4, 3, 3, 5, 1, 2, 3, 4, 1, 3, 5, 1, 2, 2, 1, 5, 3, 2];
    const PAINT = [
        [0xac, "Grassland", [2, 2, 2, 6, 2, 255]],
        [0xa3, "Forest", [4, 4, 2, 4, 4, 255]],
        [0xab, "Hills", [6, 6, 6, 2, 6, 255]],
        [0xa4, "Mountains", [255, 8, 8, 2, 8, 255]],
        [0xa6, "Swamp", [6, 6, 6, 6, 2, 255]],
        [0xa7, "Tundra", [8, 8, 8, 8, 8, 255]],
        [0xa5, "Desert", [4, 4, 4, 4, 2, 255]],
    ];
    const terrainGroups = [
        ["Ocean", "#193b58", 0, 0x259], ["Lake", "#428aaa", 0x12, [0xc5, 0xc8]],
        ["Shore", "#316785", [2, 0xa1], [0xc9, 0xe8], [0x1c4, 0x1d3], [0x1d9, 0x258]],
        ["Grassland", "#80a653", 1, 0xa2, [0xac, 0xad], 0xb4],
        ["Forest", "#3b7552", 0xa3, [0xb7, 0xb8]], ["Hills", "#937e47", 0xab, [0x113, 0x123]],
        ["Mountains", "#a99c97", 0xa4, [0x103, 0x112]], ["Swamp", "#4d6c67", 0xa6, [0xb1, 0xb2]],
        ["Desert", "#cdab68", 0xa5, [0xae, 0xb0], [0x124, 0x1c3]],
        ["Tundra", "#c4d0c7", 0xa7, [0xb5, 0xb6], [0x25a, 0x2f9]],
        ["River", "#6aadb0", [0xb9, 0xc4], [0xe9, 0x102], [0x1d4, 0x1d8]],
        ["Sorcery node", "#a68ceb", 0xa8], ["Nature node", "#82d366", 0xa9],
        ["Chaos node", "#f17063", 0xaa], ["Volcano", "#a74f4a", 0xb3],
    ];
    const terrainInfo = Array.from({length: 770}, () => ["Unknown", "#665972"]);
    // Apply ranges in reverse so the lake exception takes priority over shore.
    for (const [name, color, ...ranges] of terrainGroups.toReversed()) {
        for (const range of ranges) {
            const [lo, hi] = Array.isArray(range) ? range : [range, range];
            for (let i = lo; i <= hi; i++) terrainInfo[i] = [name, color];
        }
    }
    const terrainType = id => terrainInfo[id] ?? ["Unknown", "#665972"];
    const paintable = id => PAINT.some(([, name]) => name === terrainType(id)[0]);
    const water = id => ["Ocean", "Shore", "Lake"].includes(terrainType(id)[0]);
    const int = (n, min, max, label) => {
        if (!Number.isInteger(n) || n < min || n > max) {
            throw new Error(`${label} must be a whole number from ${min} to ${max}.`);
        }
        return n;
    };
    const same = (a, b) => a.plane === b.plane && a.x === b.x && a.y === b.y;

    class Save {
        constructor(input) {
            if (input.byteLength !== SIZE) {
                throw new Error(`Expected an uncompressed ${SIZE.toLocaleString()}-byte DOS .GAM file; got ${input.byteLength.toLocaleString()} bytes.`);
            }
            this.bytes = new Uint8Array(input).slice();
            this.view = new DataView(this.bytes.buffer);
            this.players = this.read("i16", OFF.game);
            this.cities = this.read("i16", OFF.game + 8);
            this.units = this.read("i16", OFF.game + 10);
            this.turn = this.read("u16", OFF.game + 12);
            if (this.players < 1 || this.players > 5 || this.cities < 0 || this.cities > 100 || this.units < 0 || this.units > 1009) {
                throw new Error("Invalid wizard, city or unit count. This does not look like a supported DOS save.");
            }
        }

        read(type, offset) {
            switch (type) {
                case "u8": return this.bytes[offset];
                case "i8": return this.view.getInt8(offset);
                case "u16": return this.view.getUint16(offset, true);
                case "i16": return this.view.getInt16(offset, true);
                case "u32": return this.view.getUint32(offset, true);
                case "i32": return this.view.getInt32(offset, true);
                default: throw new Error(`Unknown field type: ${type}`);
            }
        }

        write(type, offset, value) {
            // Validate before using DataView (which would otherwise wrap out-of-range values).
            switch (type) {
                case "u8": this.view.setUint8(offset, int(value, 0, 255, "Value")); break;
                case "i8": this.view.setInt8(offset, int(value, -128, 127, "Value")); break;
                case "u16": this.view.setUint16(offset, int(value, 0, 65535, "Value"), true); break;
                case "i16": this.view.setInt16(offset, int(value, -32768, 32767, "Value"), true); break;
                case "u32": this.view.setUint32(offset, int(value, 0, 0xffffffff, "Value"), true); break;
                case "i32": this.view.setInt32(offset, int(value, -2147483648, 2147483647, "Value"), true); break;
                default: throw new Error(`Unknown field type: ${type}`);
            }
        }

        name(offset, length) {
            let text = "";
            for (const b of this.bytes.subarray(offset, offset + length)) {
                if (!b) break;
                text += b >= 128 ? CP437[b - 128] : b >= 32 && b < 127 ? String.fromCharCode(b) : "�";
            }
            return text;
        }

        setName(offset, length, text) {
            const encoded = Array.from(text, ch => {
                const ascii = ch.charCodeAt(0), extended = CP437.indexOf(ch);
                if (ascii >= 32 && ascii <= 126) return ascii;
                if (extended >= 0) return 128 + extended;
                throw new Error("Names must use DOS code page 437 characters.");
            });
            if (encoded.length >= length || !text.trim()) throw new Error(`Enter a name of 1–${length - 1} DOS characters.`);
            this.bytes.set(encoded, offset);
            // Retain the original bytes beyond the new terminator.
            this.bytes[offset + encoded.length] = 0;
        }

        wizard(i) { return OFF.wizard + int(i, 0, 5, "Wizard") * 1224; }
        city(i) { return OFF.city + int(i, 0, this.cities - 1, "City") * 114; }
        unit(i) { return OFF.unit + int(i, 0, this.units - 1, "Unit") * 32; }
        wizardName(i) { return i === 5 ? "Neutral" : this.name(this.wizard(i) + 1, 20) || `Wizard ${i}`; }
        cityName(i) { return this.name(this.city(i), 14) || `City ${i}`; }

        position(offset) {
            return {x: this.bytes[offset], y: this.bytes[offset + 1], plane: this.bytes[offset + 2]};
        }

        tileIndex({plane, x, y}) {
            return int(plane, 0, 1, "Plane") * AREA + int(y, 0, HEIGHT - 1, "Y") * WIDTH + int(x, 0, WIDTH - 1, "X");
        }

        tile(position) {
            const i = this.tileIndex(position);
            return {id: this.read("u16", OFF.terrain + i * 2), resource: this.bytes[OFF.resource + i], flags: this.bytes[OFF.flags + i]};
        }

        setTile(position, {id, resource, corruption}) {
            const i = this.tileIndex(position), old = this.tile(position);
            if (id !== old.id) {
                const choice = PAINT.find(([index]) => index === id);
                if (!choice || !paintable(old.id)) throw new Error("Only ordinary land terrain can be repainted.");
                this.write("u16", OFF.terrain + i * 2, id);
                if (!(old.flags & 0x18)) {
                    const start = OFF.costs + position.plane * 6 * AREA + i % AREA;
                    choice[2].forEach((cost, mode) => { this.bytes[start + mode * AREA] = cost; });
                }
            }
            if (resource !== old.resource) this.write("u8", OFF.resource + i, resource);
            if (corruption !== Boolean(old.flags & 0x20)) {
                this.bytes[OFF.flags + i] = (old.flags & ~0x20) | (corruption ? 0x20 : 0);
            }
        }

        setPopulation(i, population, growth, farmers) {
            const a = this.city(i), old = this.bytes[a + 20], oldFarmers = this.bytes[a + 21];
            if (population !== old) {
                if (!old || !population) throw new Error("Converting between cities and outposts is not supported.");
                int(population, 1, 25, "Population (thousands)");
                this.bytes[a + 20] = population;
                this.bytes[a + 19] = Math.min(5, Math.ceil(population / 4));
            }
            if (growth !== this.read("i16", a + 24)) {
                this.write("i16", a + 24, int(growth, old ? -99 : 1, old ? 99 : 9, "Growth progress"));
            }
            if (population !== old || farmers !== oldFarmers) {
                if (population < old && farmers === oldFarmers) farmers = Math.min(farmers, population);
                this.bytes[a + 21] = int(farmers, 0, population, "Farmers");
            }
        }

        buildingStates(i) {
            const a = this.city(i);
            return Array.from({length: 36}, (_, id) => this.read("i8", a + 31 + id));
        }

        setBuildings(i, states) {
            const a = this.city(i), old = this.buildingStates(i);
            const present = n => n === 0 || n === 1;
            let count = 0, upkeep = 0;
            for (let id = 3; id < old.length; id++) {
                const state = states[id];
                if (state === old[id]) continue;
                int(state, -1, 2, "Building state");
                if (!this.bytes[a + 20]) throw new Error("Outposts cannot have buildings.");
                const delta = Number(present(state)) - Number(present(old[id]));
                count += delta;
                upkeep += delta * UPKEEP[id];
                this.write("i8", a + 31 + id, state);
                if (delta > 0 && this.read("i16", a + 28) === id) {
                    // Don't complete the same building a second time on the next turn.
                    this.write("i16", a + 28, 1); // Trade Goods
                    this.write("i16", a + 94, 0);
                }
            }
            if (count) this.write("u8", a + 30, Math.max(0, Math.min(33, this.bytes[a + 30] + count)));
            if (upkeep) this.write("u8", a + 97, Math.max(0, Math.min(255, this.bytes[a + 97] + upkeep)));
        }

        stacks() {
            const groups = new Map();
            for (let i = 0; i < this.units; i++) {
                const a = this.unit(i), pos = this.position(a), owner = this.bytes[a + 3];
                if (pos.x >= WIDTH || pos.y >= HEIGHT || pos.plane > 1 || owner > 5) continue;
                const key = `${owner}:${pos.plane}:${pos.x}:${pos.y}`;
                if (!groups.has(key)) groups.set(key, {...pos, owner, key, units: []});
                groups.get(key).units.push(i);
            }
            return Array.from(groups.values());
        }

        moveStack(key, destination) {
            this.tileIndex(destination);
            const stacks = this.stacks(), stack = stacks.find(s => s.key === key);
            if (!stack) throw new Error("Stack not found.");
            if (same(stack, destination)) return;
            if (stack.units.some(i => this.read("i16", this.unit(i) + 20) !== 0)) {
                throw new Error("Move the stack out of the plane tower in the game first.");
            }
            const from = this.tile(stack).id, to = this.tile(destination).id;
            if (terrainType(from)[0] === "Unknown" || terrainType(to)[0] === "Unknown" || water(from) !== water(to)) {
                throw new Error("Relocate a stack to the same kind of surface (land or water).");
            }
            const occupied = stacks.filter(s => same(s, destination));
            if (occupied.some(s => s.owner !== stack.owner)) throw new Error("The destination has a hostile stack.");
            if (stack.units.length + occupied.reduce((n, s) => n + s.units.length, 0) > 9) {
                throw new Error("A stack cannot contain more than nine units.");
            }
            for (let i = 0; i < this.cities; i++) {
                const a = this.city(i);
                if (same(this.position(a + 15), destination) && this.bytes[a + 18] !== stack.owner) {
                    throw new Error("The destination has a hostile city.");
                }
            }
            for (const i of stack.units) {
                const a = this.unit(i);
                this.bytes.set([destination.x, destination.y, destination.plane], a);
                this.bytes.set([0, 0, 0], a + 9); // destination X/Y and order status (ready)
                this.bytes[a + 7] = 0; // finished
                this.bytes[a + 16] = 0; // move failed
            }
        }

        hero(i) {
            const a = this.unit(i), owner = this.bytes[a + 3], type = this.bytes[a + 5], slot = this.read("i8", a + 6);
            if (owner > 5 || type >= 35 || slot < 0 || slot >= 6) return null;
            const roster = this.wizard(owner) + 118 + slot * 28;
            if (this.read("i16", roster) !== i) return null;
            return {owner, type, slot, roster, stats: (owner * 35 + type) * 12, unit: i};
        }

        setExperience(i, value) {
            const a = this.unit(i), type = this.bytes[a + 5], owner = this.bytes[a + 3];
            if (type >= 154 || owner > 5) throw new Error("This unit does not gain experience.");
            const max = type < 35 ? 8 : 3;
            this.write("i16", a + 14, int(value, 0, XP[max], "Experience"));
            const base = XP.findLastIndex(n => n <= value);
            const wizard = this.wizard(owner);
            let enchantments = this.read("u32", a + 24);
            if (base >= 3 && (enchantments & 0x01000000)) {
                enchantments = (enchantments & ~0x01000000) >>> 0;
                this.write("u32", a + 24, enchantments);
            }
            let rank = (enchantments & 0x01000000) ? 3 : base;
            if (this.read("i8", wizard + 0x65) > 0) rank++;
            if (this.bytes[wizard + 0x482 + 0x11] && !(this.bytes[a + 23] & 0x20)) rank++;
            this.bytes[a + 12] = Math.min(8, rank);
        }
    }

    globalThis.MoMSave = {Save, SIZE, WIDTH, HEIGHT, PAINT, terrainType, paintable};
})();
