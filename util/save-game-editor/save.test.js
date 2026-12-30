const assert = require("node:assert/strict");
const {readFileSync} = require("node:fs");
const {join} = require("node:path");
const {gunzipSync} = require("node:zlib");
const {test} = require("node:test");
require("./save.js");
const {Save, SIZE, terrainType, paintable} = MoMSave;
const fixture = gunzipSync(readFileSync(join(__dirname, "../../game/magic/load/files/save1.gam.gz")));
const newSave = () => new Save(fixture);

function changedBytes(before, after) {
    return Array.from(after.keys()).filter(i => before[i] !== after[i]);
}

test("opens an authentic DOS save without changing any bytes", () => {
    const save = newSave();
    assert.equal(fixture.length, SIZE);
    assert.deepEqual(save.bytes, new Uint8Array(fixture));
    assert.ok(save.cities > 0);
    assert.ok(save.units > 0);
    assert.ok(save.wizardName(0));
    assert.deepEqual(new Save(save.bytes.buffer).bytes, save.bytes);
    save.bytes[0] ^= 0xff;
    assert.notEqual(save.bytes[0], fixture[0]);
});

test("rejects truncation and impossible table counts", () => {
    assert.throws(() => new Save(fixture.subarray(0, 1000)), /123,300/);
    const corrupt = Buffer.from(fixture);
    corrupt.writeInt16LE(101, 2528);
    assert.throws(() => new Save(corrupt), /count/);
    corrupt.writeInt16LE(1, 2528);
    corrupt.writeInt16LE(-1, 2530);
    assert.throws(() => new Save(corrupt), /count/);
});

test("DOS names preserve padding and reject unsupported characters", () => {
    const save = newSave(), offset = save.wizard(0) + 1;
    save.setName(offset, 20, "Éric");
    assert.equal(save.name(offset, 20), "Éric");
    assert.equal(save.bytes[offset], 144);
    assert.ok(changedBytes(fixture, save.bytes).every(i => i >= offset && i <= offset + 4));
    assert.throws(() => save.setName(offset, 20, "🧙"), /437/);
    assert.throws(() => save.setName(offset, 20, "x".repeat(20)), /1–19/);
});

test("Myrror terrain, resource and corrosion edits use separate plane offsets", () => {
    const save = newSave();
    let square;
    for (let i = 0; i < 2400; i++) {
        const pos = {plane: 1, x: i % 60, y: Math.floor(i / 60)};
        const tile = save.tile(pos);
        if (paintable(tile.id) && tile.id !== 0xa3 && !(tile.flags & 0x18)) { square = pos; break; }
    }
    assert.ok(square);
    const old = save.tile(square), mirror = {...square, plane: 0};
    const untouched = save.tile(mirror);
    const i = square.x + 60 * square.y;
    save.setTile(square, {id: 0xa3, resource: 9, corruption: !(old.flags & 0x20)});
    assert.equal(save.tile(square).id, 0xa3);
    assert.equal(save.tile(square).resource, 9);
    assert.equal(save.tile(square).flags, old.flags ^ 0x20);
    assert.deepEqual(save.tile(mirror), untouched);
    const movement = Array.from({length: 6}, (_, mode) => 88788 + (6 + mode) * 2400 + i);
    assert.deepEqual(movement.map(offset => save.bytes[offset]), [4, 4, 2, 4, 4, 255]);
    const changed = new Set([9880 + (2400 + i) * 2, 9881 + (2400 + i) * 2, 79188 + 2400 + i, 117688 + 2400 + i, ...movement]);
    assert.ok(changedBytes(fixture, save.bytes).every(offset => changed.has(offset)));
    assert.throws(() => save.setTile(square, {id: 0, resource: 0, corruption: false}), /ordinary land/);
});

test("city population and buildings maintain dependent fields", () => {
    const save = newSave(), a = save.city(0);
    // Use a deterministic city record on top of the original-save fixture.
    save.bytes.set([5, 19, 15], a + 19);
    save.setPopulation(0, 9, 30, 15);
    assert.deepEqual([...save.bytes.subarray(a + 19, a + 22)], [3, 9, 9]);
    assert.equal(save.read("i16", a + 24), 30);
    assert.throws(() => save.setPopulation(0, 0, 0, 0), /outposts/);

    const granary = 29;
    save.write("i8", a + 31 + granary, -1);
    save.bytes[a + 30] = 5;
    save.bytes[a + 97] = 8;
    save.write("i16", a + 28, granary);
    save.write("i16", a + 94, 5);
    const states = save.buildingStates(0);
    states[granary] = 1;
    save.setBuildings(0, states);
    assert.equal(save.bytes[a + 30], 6);
    assert.equal(save.bytes[a + 97], 9);
    assert.equal(save.read("i16", a + 28), 1);
    assert.equal(save.read("i16", a + 94), 0);
    states[granary] = -1;
    save.setBuildings(0, states);
    assert.equal(save.bytes[a + 30], 5);
    assert.equal(save.bytes[a + 97], 8);
});

test("stack relocation respects capacity, ownership and surface", () => {
    const data = Buffer.from(fixture);
    data.writeInt16LE(0, 2528);
    data.writeInt16LE(11, 2530);
    const save = new Save(data);
    for (let i = 0; i < 11; i++) {
        const a = save.unit(i);
        save.bytes.fill(0, a, a + 32);
        save.bytes.set([i < 2 ? 1 : 2, 0, 0, 0], a);
        save.bytes.set([1, 2, 3], a + 9);
    }
    for (const x of [1, 2, 3]) save.write("u16", 9880 + 2 * x, 0xac);
    save.write("u16", 9880 + 2 * 4, 0);
    const stack = save.stacks()[0];
    assert.throws(() => save.moveStack(stack.key, {plane: 0, x: 2, y: 0}), /nine/);
    save.bytes[save.unit(2) + 3] = 1;
    assert.throws(() => save.moveStack(stack.key, {plane: 0, x: 2, y: 0}), /hostile/);
    assert.throws(() => save.moveStack(stack.key, {plane: 0, x: 4, y: 0}), /surface/);
    save.moveStack(stack.key, {plane: 0, x: 3, y: 0});
    for (const i of [0, 1]) {
        const a = save.unit(i);
        assert.deepEqual(save.position(a), {plane: 0, x: 3, y: 0});
        assert.deepEqual([...save.bytes.subarray(a + 9, a + 12)], [0, 0, 0]);
    }
    assert.deepEqual(save.position(save.unit(2)), {plane: 0, x: 2, y: 0});
    assert.equal(terrainType(0x12)[0], "Lake");
});

test("active hero lookup requires a consistent roster link and XP updates level", () => {
    const save = newSave(), a = save.unit(0), wizard = save.wizard(0);
    save.bytes.set([0, 4, 0, 1], a + 3);
    save.write("i16", wizard + 118 + 28, -1);
    assert.equal(save.hero(0), null);
    save.write("i16", wizard + 118 + 28, 0);
    const hero = save.hero(0);
    assert.equal(hero.roster, wizard + 146);
    assert.equal(hero.stats, 0);
    save.write("u32", a + 24, 0x01000000);
    save.write("u8", wizard + 0x65, 1);
    save.write("u8", wizard + 0x482 + 0x11, 0);
    save.setExperience(0, 200);
    assert.equal(save.read("i16", a + 14), 200);
    assert.equal(save.read("u32", a + 24), 0);
    assert.equal(save.read("i8", a + 12), 5);
    assert.throws(() => save.setExperience(0, 1100), /Experience/);
});
