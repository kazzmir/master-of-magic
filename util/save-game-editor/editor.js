(() => {
    "use strict";
    const {Save, SIZE, WIDTH, HEIGHT, PAINT, terrainType, paintable} = MoMSave;
    const {units, buildings, races, retorts, abilities, resources} = MoMCatalog;
    const $ = id => document.getElementById(id);
    const planes = [[0, "Arcanus"], [1, "Myrror"]];
    const planeName = i => planes[i]?.[1] ?? `Plane ${i}`;
    const banners = ["Blue", "Green", "Purple", "Red", "Yellow"];
    const bannerColors = ["#6cbdff", "#a3e676", "#d2a6ff", "#ff8f81", "#ffe289", "#ddcbb0"];
    const at = (a, b) => a.x === b.x && a.y === b.y && a.plane === b.plane;
    const coords = ({plane, x, y}) => `${planeName(plane)} · (${x}, ${y})`;
    const hex = n => `0x${n.toString(16).toUpperCase().padStart(2, "0")}`;
    const unitName = n => units[n] ?? `Unit type ${n}`;
    let original, save, lastDownload, filename, tab = "map", history = [], redo = [], forms = [];
    let tile, wizard, city, selectedUnit, selectedHero;

    function el(tag, {parent, text, className, ...attributes} = {}) {
        const node = document.createElement(tag);
        if (text !== undefined) node.textContent = text;
        if (className) node.className = className;
        for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, value);
        parent?.append(node);
        return node;
    }
    const hint = (parent, text) => el("p", {parent, className: "hint", text});
    const card = (parent, className = "") => el("section", {parent, className: `card flow ${className}`});
    const grid = parent => el("div", {parent, className: "field-grid"});
    const button = (parent, text, click) => {
        const control = el("button", {parent, text, type: "button"});
        control.addEventListener("click", click);
        return control;
    };
    const matches = (a, b) => a === b || (a && b && a.every((byte, i) => byte === b[i]));
    const dirty = () => save && !matches(save.bytes, lastDownload ?? original);
    const pending = () => forms.some(form => form.changed());

    function message(text = "", error = false) {
        $("status").textContent = text;
        $("status").classList.toggle("error", error);
    }
    function toolbar() {
        $("file-info").textContent = save ? `${filename} · Turn ${save.turn} · ${save.players} wizards · ${save.cities} cities · ${save.units} units${dirty() ? " · Not downloaded" : ""}` : "No save open";
        $("undo").disabled = !history.length;
        $("redo").disabled = !redo.length;
        $("download").disabled = !save;
    }
    function navigate(change) {
        if (pending() && !window.confirm("Discard the changes you haven't applied?")) return false;
        change();
        message();
        render();
        return true;
    }
    function openTab(destination, change = () => {}) {
        return navigate(() => { tab = destination; change(); });
    }

    function select(parent, title, options, value) {
        const label = el("label", {parent, className: "field"});
        el("span", {parent: label, text: title});
        const control = el("select", {parent: label});
        fillSelect(control, options, value);
        return control;
    }
    function fillSelect(control, options, value) {
        control.replaceChildren();
        for (const [id, label] of options) el("option", {parent: control, value: id, text: label});
        if (value !== undefined) control.value = value;
    }
    function picker(parent, title, options, value, change, searchable = false) {
        const panel = el("div", {parent, className: "flow"});
        let search;
        if (searchable) {
            const label = el("label", {parent: panel, className: "field"});
            el("span", {parent: label, text: `Filter ${title.toLowerCase()} list`});
            search = el("input", {parent: label, type: "search", placeholder: "Search names, owner, or location"});
        }
        const control = select(panel, title, options, value);
        search?.addEventListener("input", () => {
            const query = search.value.trim().toLowerCase();
            const filtered = options.filter(([, label]) => label.toLowerCase().includes(query));
            if (!filtered.some(([id]) => String(id) === String(value))) filtered.unshift([value, "— Choose a match —"]);
            fillSelect(control, filtered, value);
        });
        control.addEventListener("change", () => {
            if (!navigate(() => change(Number(control.value)))) control.value = value;
        });
        return control;
    }

    function form(parent, saveLabel, update) {
        const node = el("form", {parent, className: "flow"});
        const readers = [];
        const field = (parent, name) => {
            const label = el("label", {parent, className: "field"});
            el("span", {parent: label, text: name});
            return label;
        };
        const track = (initial, value) => { readers.push(() => value() !== initial); return value; };
        const api = {
            node,
            changed: () => readers.some(check => check()),
            number(parent, label, value, min, max) {
                const control = el("input", {parent: field(parent, label), type: "number", step: 1, required: "", value,
                    min: Math.min(value, min), max: Math.max(value, max)});
                return track(value, () => control.valueAsNumber);
            },
            text(parent, label, value, max) {
                const control = el("input", {parent: field(parent, label), type: "text", maxlength: max, value});
                return track(value, () => control.value);
            },
            choice(parent, label, value, options) {
                if (!options.some(([id]) => id === value)) options = [[value, `Stored value (${value})`], ...options];
                const control = select(parent, label, options, value);
                return track(value, () => Number(control.value));
            },
            check(parent, label, value) {
                const wrapper = el("label", {parent, className: "check"});
                const control = el("input", {parent: wrapper, type: "checkbox"});
                control.checked = value;
                el("span", {parent: wrapper, text: label});
                return track(value, () => control.checked);
            },
            fixedName(parent, label, offset, size) {
                const name = save.name(offset, size), value = api.text(parent, label, name, size - 1);
                return draft => { if (value() !== name) draft.setName(offset, size, value()); };
            },
            scalar(parent, label, type, offset, min, max) {
                const before = save.read(type, offset), value = api.number(parent, label, before, min, max);
                return draft => {
                    const after = value();
                    if (after === before) return;
                    if (!Number.isInteger(after) || after < min || after > max) throw new Error(`${label}: enter a value from ${min} to ${max}.`);
                    draft.write(type, offset, after);
                };
            },
            finish() {
                const actions = el("div", {parent: node, className: "actions"});
                const submit = el("button", {parent: actions, type: "submit", className: "primary", text: saveLabel});
                const reset = button(actions, "Reset form", () => { node.reset(); refresh(); message(); });
                // Selects and checkboxes are assigned after creation: preserve those defaults too.
                for (const select of node.querySelectorAll("select")) select.options[select.selectedIndex].defaultSelected = true;
                for (const check of node.querySelectorAll("input[type=checkbox]")) check.defaultChecked = check.checked;
                const refresh = () => { submit.disabled = reset.disabled = !api.changed(); };
                node.addEventListener("input", refresh);
                refresh();
                forms.push(api);
            },
        };
        node.addEventListener("submit", event => {
            event.preventDefault();
            if (!api.changed()) return;
            if (forms.some(other => other !== api && other.changed())) {
                message("Apply or reset the pending changes in the other form first.", true);
                return;
            }
            try {
                const draft = new Save(save.bytes);
                update(draft);
                if (!matches(draft.bytes, save.bytes)) {
                    history.push(save);
                    if (history.length > 32) history.shift();
                    redo = [];
                    save = draft;
                }
                render();
                message("Changes applied.");
            } catch (error) {
                message(error.message, true);
            }
        });
        return api;
    }

    function renderMap(parent) {
        const layout = el("div", {parent, className: "layout"});
        const mapCard = card(layout);
        const plane = select(mapCard, "World plane", planes, tile.plane);
        plane.addEventListener("change", () => {
            if (!navigate(() => { tile.plane = Number(plane.value); })) plane.value = tile.plane;
        });
        const cell = 12;
        const canvas = el("canvas", {parent: mapCard, width: WIDTH * cell, height: HEIGHT * cell, tabindex: 0,
            "aria-label": `Map of ${planeName(tile.plane)}. Selected column ${tile.x}, row ${tile.y}. Use arrow keys to select a tile.`});
        const ctx = canvas.getContext("2d");
        const legend = new Map();
        for (let y = 0; y < HEIGHT; y++) {
            for (let x = 0; x < WIDTH; x++) {
                const {id, flags, resource} = save.tile({plane: tile.plane, x, y});
                const [name, color] = terrainType(id);
                legend.set(name, color);
                ctx.fillStyle = color;
                ctx.fillRect(x * cell, y * cell, cell, cell);
                if (flags & 0x18 || resource) {
                    ctx.fillStyle = resource ? "#fae4a5" : "#362b24";
                    ctx.fillRect(x * cell + 5, y * cell + 5, resource ? 3 : 2, resource ? 3 : 2);
                }
            }
        }
        const ownerColor = owner => bannerColors[owner === 5 ? 5 : save.read("u8", save.wizard(owner) + 22)] ?? "#fff";
        const hereCities = [];
        for (let i = 0; i < save.cities; i++) {
            const a = save.city(i), pos = save.position(a + 15), owner = save.read("u8", a + 18);
            if (pos.plane !== tile.plane || pos.x >= WIDTH || pos.y >= HEIGHT) continue;
            ctx.fillStyle = owner <= 5 ? ownerColor(owner) : "#fff";
            ctx.fillRect(pos.x * cell + 2, pos.y * cell + 2, 8, 8);
            ctx.strokeStyle = "#141c20";
            ctx.strokeRect(pos.x * cell + 2, pos.y * cell + 2, 8, 8);
            if (at(pos, tile)) hereCities.push(i);
        }
        const hereStacks = [];
        for (const stack of save.stacks()) {
            if (stack.plane !== tile.plane) continue;
            ctx.fillStyle = ownerColor(stack.owner);
            ctx.beginPath();
            ctx.arc(stack.x * cell + 7.5, stack.y * cell + 7.5, 2.8, 0, 2 * Math.PI);
            ctx.fill();
            ctx.strokeStyle = "#141c20";
            ctx.stroke();
            if (at(stack, tile)) hereStacks.push(stack);
        }
        ctx.strokeStyle = "#fff";
        ctx.lineWidth = 2;
        ctx.strokeRect(tile.x * cell + 1, tile.y * cell + 1, cell - 2, cell - 2);
        const choose = (x, y) => {
            if (navigate(() => { tile.x = x; tile.y = y; })) $("workspace").querySelector("canvas").focus();
        };
        canvas.addEventListener("click", event => {
            const box = canvas.getBoundingClientRect();
            choose(Math.max(0, Math.min(WIDTH - 1, Math.floor((event.clientX - box.left) * WIDTH / box.width))),
                Math.max(0, Math.min(HEIGHT - 1, Math.floor((event.clientY - box.top) * HEIGHT / box.height))));
        });
        canvas.addEventListener("keydown", event => {
            const direction = {ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1]}[event.key];
            if (!direction) return;
            event.preventDefault();
            choose((tile.x + direction[0] + WIDTH) % WIDTH, Math.max(0, Math.min(HEIGHT - 1, tile.y + direction[1])));
        });
        hint(mapCard, "Click a square or use the arrow keys. Squares mark cities; circles mark armies; gold dots mark resources.");
        const list = el("ul", {parent: mapCard, className: "legend"});
        for (const [name, color] of [...legend].sort(([a], [b]) => a.localeCompare(b))) {
            const li = el("li", {parent: list});
            el("span", {parent: li, className: "swatch"}).style.background = color;
            el("span", {parent: li, text: name});
        }
        const detail = card(layout);
        const data = save.tile(tile);
        el("h2", {parent: detail, text: coords(tile)});
        el("p", {parent: detail, className: "badge", text: `${terrainType(data.id)[0]} · Tile ${hex(data.id)}${data.flags & 0x18 ? " · Road" : ""}`});
        for (const i of hereCities) button(detail, `City: ${save.cityName(i)}`, () => openTab("cities", () => { city = i; }));
        for (const s of hereStacks) button(detail, `Army: ${save.wizardName(s.owner)} (${s.units.length})`, () => openTab("armies", () => { selectedUnit = s.units[0]; }));
        const editor = form(detail, "Apply tile", draft => draft.setTile(tile, {id: id(), resource: resource(), corruption: corruption()}));
        const choices = [[data.id, `Keep current (${hex(data.id)})`]];
        if (paintable(data.id)) choices.push(...PAINT.filter(([id]) => id !== data.id).map(([id, name]) => [id, name]));
        const id = editor.choice(editor.node, "Terrain", data.id, choices);
        const resource = editor.choice(editor.node, "Resource", data.resource, resources);
        const corruption = editor.check(editor.node, "Corrupted", Boolean(data.flags & 0x20));
        if (!paintable(data.id)) hint(editor.node, "Water, river, node and special terrain cannot be repainted.");
        editor.finish();
    }

    function renderWizards(parent) {
        const panel = card(parent, "record");
        el("h2", {parent: panel, text: "Wizards"});
        picker(panel, "Wizard", Array.from({length: save.players}, (_, i) => [i, `${i}: ${save.wizardName(i)}`]), wizard, i => { wizard = i; });
        const a = save.wizard(wizard);
        const edit = form(panel, "Apply wizard", draft => {
            fields.forEach(update => update(draft));
            if (banner() !== beforeBanner) draft.write("u8", a + 22, banner());
            if ((save.read("i16", a + 0x60) !== draft.read("i16", a + 0x60) || save.read("i16", a + 0x62) !== draft.read("i16", a + 0x62)) &&
                draft.read("i16", a + 0x60) > 0 && draft.read("i16", a + 0x62) > 0) {
                throw new Error("A wizard cannot use both Life and Death books.");
            }
        });
        const basics = grid(edit.node);
        const fields = [
            edit.fixedName(basics, "Name", a + 1, 20),
            edit.scalar(basics, "Gold reserve", "i16", a + 0x356, 0, 32767),
            edit.scalar(basics, "Mana reserve", "i16", a + 0x25c, 0, 32767),
            edit.scalar(basics, "Fame", "u16", a + 0x24, 0, 32767),
            edit.scalar(basics, "Casting skill left this turn", "u16", a + 0x54, 0, 32767),
        ];
        const beforeBanner = save.read("u8", a + 22);
        const banner = edit.choice(basics, "Banner", beforeBanner, banners.map((name, i) => [i, name]));
        el("h3", {parent: edit.node, text: "Spellbooks"});
        const books = grid(edit.node);
        for (const [i, name] of ["Nature", "Sorcery", "Chaos", "Life", "Death"].entries()) {
            fields.push(edit.scalar(books, name, "i16", a + 0x5a + 2 * i, 0, 11));
        }
        hint(edit.node, "Changing books does not add or remove spells from the wizard's spell library.");
        el("h3", {parent: edit.node, text: "Retorts"});
        const traits = grid(edit.node);
        retorts.forEach((name, i) => {
            const offset = a + 0x64 + i, before = save.read("i8", offset) > 0;
            const value = edit.check(traits, name, before);
            fields.push(draft => { if (value() !== before) draft.write("i8", offset, Number(value())); });
        });
        edit.finish();
    }

    function renderCities(parent) {
        const panel = card(parent, "record");
        el("h2", {parent: panel, text: "Cities"});
        if (!save.cities) { hint(panel, "This save has no cities."); return; }
        const cityLabel = i => {
            const a = save.city(i), owner = save.read("u8", a + 18);
            return `${save.cityName(i)} · ${owner <= 5 ? save.wizardName(owner) : `owner ${owner}`} · ${coords(save.position(a + 15))} · #${i}`;
        };
        picker(panel, "City", Array.from({length: save.cities}, (_, i) => [i, cityLabel(i)]), city, i => { city = i; }, true);
        const a = save.city(city), pos = save.position(a + 15), oldPop = save.read("u8", a + 20);
        el("p", {parent: panel, className: "badge", text: `${races[save.read("u8", a + 14)] ?? "Unknown race"} · ${oldPop ? "City" : "Outpost"}`});
        if (pos.x < WIDTH && pos.y < HEIGHT && pos.plane < 2) {
            button(panel, "Show on map", () => openTab("map", () => { tile = pos; }));
        }
        const edit = form(panel, "Apply city", draft => {
            rename(draft);
            draft.setPopulation(city, population(), growth(), farmers());
            draft.setBuildings(city, states.map(read => read()));
        });
        const basics = grid(edit.node);
        const rename = edit.fixedName(basics, "Name", a, 14);
        const population = oldPop ? edit.number(basics, "Population (thousands)", oldPop, 1, 25) : () => 0;
        const grow = save.read("i16", a + 24);
        const growth = edit.number(basics, oldPop ? "Growth progress (×10)" : "Outpost progress", grow, oldPop ? -99 : 1, oldPop ? 99 : 9);
        const farmers = oldPop ? edit.number(basics, "Farmers", save.read("u8", a + 21), 0, 25) : () => save.read("u8", a + 21);
        const states = save.buildingStates(city).map(value => () => value);
        if (oldPop) {
            hint(edit.node, "Lowering population also reduces the farmer count if needed. The game recalculates city yields as it runs.");
            el("h3", {parent: edit.node, text: "Buildings"});
            hint(edit.node, "Replaced means an upgrade has superseded this building. Prerequisites and race restrictions are not enforced by this editor.");
            const list = grid(edit.node);
            list.classList.add("buildings");
            const choices = [[-1, "Not built"], [1, "Built"], [0, "Replaced"], [2, "Sold / destroyed"]];
            for (let i = 3; i < buildings.length; i++) states[i] = edit.choice(list, buildings[i], states[i](), choices);
        }
        edit.finish();
    }

    function unitLabel(i) {
        const a = save.unit(i), hero = save.hero(i), type = unitName(save.read("u8", a + 5));
        const name = hero && save.name(hero.roster + 2, 14);
        return `${name && name !== type ? `${name} (${type})` : type} · #${i}`;
    }
    function experience(editor, parent, i) {
        const a = save.unit(i), type = save.read("u8", a + 5), before = save.read("i16", a + 14);
        if (type >= 154) return () => {};
        const value = editor.number(parent, "Experience", before, 0, type < 35 ? 1000 : 120);
        return draft => { if (before !== value()) draft.setExperience(i, value()); };
    }

    function renderArmies(parent) {
        const piles = save.stacks(), panel = card(parent, "record");
        el("h2", {parent: panel, text: "Armies"});
        if (!piles.length) { hint(panel, "This save has no on-map units."); return; }
        const stack = piles.find(s => s.units.includes(selectedUnit)) ?? piles[0];
        if (!stack.units.includes(selectedUnit)) selectedUnit = stack.units[0];
        const stackLabel = s => `${save.wizardName(s.owner)} · ${coords(s)} · ${s.units.length} unit${s.units.length === 1 ? "" : "s"}`;
        picker(panel, "Stack", piles.map(s => [s.units[0], stackLabel(s)]), stack.units[0], i => { selectedUnit = i; }, true);
        button(panel, "Show on map", () => openTab("map", () => { tile = {plane: stack.plane, x: stack.x, y: stack.y}; }));
        const move = form(panel, "Relocate stack", draft => draft.moveStack(stack.key, {plane: p(), x: x(), y: y()}));
        el("h3", {parent: move.node, text: "Stack destination"});
        const location = grid(move.node);
        const p = move.choice(location, "Destination plane", stack.plane, planes);
        const x = move.number(location, "Destination X", stack.x, 0, WIDTH - 1);
        const y = move.number(location, "Destination Y", stack.y, 0, HEIGHT - 1);
        hint(move.node, "Relocates all units in the stack and clears their current orders. Friendly stacks at the destination merge up to nine units.");
        move.finish();
        const unitPanel = card(panel);
        el("h3", {parent: unitPanel, text: "Unit details"});
        picker(unitPanel, "Unit", stack.units.map(i => [i, unitLabel(i)]), selectedUnit, i => { selectedUnit = i; });
        const i = selectedUnit, a = save.unit(i), hero = save.hero(i);
        if (hero) button(unitPanel, "Edit hero", () => openTab("heroes", () => { selectedHero = i; }));
        el("p", {parent: unitPanel, className: "badge", text: `Level ${save.read("i8", a + 12)}`});
        const detail = form(unitPanel, "Apply unit", draft => updates.forEach(write => write(draft)));
        const fields = grid(detail.node);
        const maxMoves = Math.max(0, save.read("i8", a + 4));
        const updates = [experience(detail, fields, i), detail.scalar(fields, "Damage taken", "i8", a + 17, 0, 127),
            detail.scalar(fields, "Movement left (half points)", "i8", a + 8, 0, maxMoves)];
        hint(detail.node, `Maximum movement in this save: ${maxMoves} half points.`);
        detail.finish();
    }

    function renderHeroes(parent) {
        const panel = card(parent, "record");
        el("h2", {parent: panel, text: "Active heroes"});
        const heroes = Array.from({length: save.units}, (_, i) => save.hero(i)).filter(Boolean);
        if (!heroes.length) { hint(panel, "There are no hired heroes with a linked unit in this save."); return; }
        const hero = heroes.find(h => h.unit === selectedHero) ?? heroes[0];
        selectedHero = hero.unit;
        picker(panel, "Hero", heroes.map(h => [h.unit, `${unitLabel(h.unit)} · ${save.wizardName(h.owner)}`]), selectedHero, i => { selectedHero = i; }, true);
        button(panel, "Show in army", () => openTab("armies", () => { selectedUnit = hero.unit; }));
        const editor = form(panel, "Apply hero", draft => {
            writes.forEach(write => write(draft));
            let bits = before;
            for (const [bit, value] of flags) {
                bits = value() ? bits | (1 << bit) : bits & ~(1 << bit);
            }
            if ((bits >>> 0) !== before) draft.write("u32", hero.stats + 2, bits >>> 0);
        });
        const details = grid(editor.node);
        const writes = [editor.fixedName(details, "Name", hero.roster + 2, 14), experience(editor, details, hero.unit),
            editor.scalar(details, "Casting skill", "i8", hero.stats + 6, 0, 127)];
        el("h3", {parent: editor.node, text: "Abilities"});
        const checks = grid(editor.node), before = save.read("u32", hero.stats + 2);
        const flags = abilities.map(([bit, name]) => [bit, editor.check(checks, name, Boolean(before & (1 << bit)))]);
        editor.finish();
    }

    function render() {
        toolbar();
        forms = [];
        $("workspace").replaceChildren();
        if (!save) return;
        $("welcome").hidden = true;
        $("tabs").hidden = false;
        for (const button of $("tabs").querySelectorAll("button")) button.setAttribute("aria-pressed", button.dataset.tab === tab);
        ({map: renderMap, wizards: renderWizards, cities: renderCities, armies: renderArmies, heroes: renderHeroes})[tab]($("workspace"));
    }

    $("open").addEventListener("click", () => $("file").click());
    $("file").addEventListener("change", async () => {
        const file = $("file").files[0];
        $("file").value = "";
        if (!file || ((dirty() || pending()) && !window.confirm("Discard this session and open another save?"))) return;
        try {
            if (file.size !== SIZE) throw new Error(`Choose an uncompressed ${SIZE.toLocaleString()}-byte DOS .GAM file.`);
            const next = new Save(await file.arrayBuffer());
            save = next;
            original = save.bytes;
            lastDownload = undefined;
            filename = file.name;
            history = [];
            redo = [];
            tab = "map";
            const first = save.cities ? save.position(save.city(0) + 15) : null;
            tile = first && first.x < WIDTH && first.y < HEIGHT && first.plane < 2 ? first : {plane: 0, x: 0, y: 0};
            wizard = city = selectedUnit = selectedHero = 0;
            render();
            message("Original save opened.");
        } catch (error) {
            message(error.message, true);
        }
    });
    $("tabs").addEventListener("click", event => {
        if (event.target.dataset.tab && tab !== event.target.dataset.tab) openTab(event.target.dataset.tab);
    });
    $("undo").addEventListener("click", () => {
        if (history.length && navigate(() => { redo.push(save); save = history.pop(); })) message("Edit undone.");
    });
    $("redo").addEventListener("click", () => {
        if (redo.length && navigate(() => { history.push(save); save = redo.pop(); })) message("Edit redone.");
    });
    $("download").addEventListener("click", () => {
        if (!save) return;
        if (pending()) { message("Apply or reset the pending form changes before downloading.", true); return; }
        const url = URL.createObjectURL(new Blob([save.bytes], {type: "application/octet-stream"}));
        const link = el("a", {parent: document.body, href: url, download: `${filename.replace(/\.gam$/i, "")}-edited.GAM`, hidden: ""});
        link.click();
        link.remove();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        lastDownload = save.bytes;
        toolbar();
        message("Download requested. Keep a backup of your original save.");
    });
    window.addEventListener("beforeunload", event => {
        if (dirty() || pending()) { event.preventDefault(); event.returnValue = ""; }
    });
})();
