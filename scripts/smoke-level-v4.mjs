/**
 * @file Drive the Level Builder's Ground, Layers, and Prefabs panels in Chromium with real file choosers,
 * pointer, and form input, and compare every export byte for byte.
 *
 * Every phase opens the shipped skirmish level (version 2) and checks that exporting it unchanged gives the shipped
 * bytes, then edits it with one panel and checks the exact version 4 export and that undoing everything restores the
 * shipped bytes.
 *
 * The props phase opens a version 7 level with props of its own and a version 6 level whose placements have props and checks that an unchanged export, an export
 * after adding a placement, and an export after undo keep them byte for byte.
 *
 * Usage: node scripts/smoke-level-v4.mjs [ground | layers | prefabs | props | all]
 */

import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

import { chromium } from "playwright";
import { PNG } from "pngjs";

import { serveLevelEditor } from "./level-editor-server.mjs";

const cell = 24;
const skirmishPath = fileURLToPath(new URL("../cmd/playground/levels/skirmish.json", import.meta.url));
const skirmish = await readFile(skirmishPath, "utf8");

/** A canonical version 1 level for the stamping target, with a wall at 3, 2. */
const target = `{
  "version": 1,
  "rows": [
    "........",
    "........",
    "...#....",
    "........",
    "........"
  ],
  "placements": [
    {"id": 7, "kind": "scout", "x": 0, "y": 0}
  ]
}
`;

/**
 * The skirmish with the version raised to 4 and extra text spliced in.
 * @param {{placement?: string, zone?: string, ground?: string, layers?: string}} extra - Added JSON lines.
 * @returns {string} The expected export.
 */
function skirmishV4({ placement = "", zone = "", ground = "", layers = "" }) {
  let text = skirmish.replace('"version": 2', '"version": 4');
  if (placement) text = text.replace('"x": 8, "y": 5}\n  ]', `"x": 8, "y": 5},\n    ${placement}\n  ]`);
  const tail = `${ground ? `,\n  "ground": [\n    ${ground}\n  ]` : ""}${layers ? `,\n  "layers": [${layers}]` : ""}\n}\n`;
  return text.replace(/\n  \]\n\}\n$/, `${zone ? `,\n    ${zone}` : ""}\n  ]${tail}`);
}

/**
 * Read the editor's state and the visible status.
 * @param {import("playwright").Page} page - Editor page.
 * @returns {Promise<any>} State without terrain, plus status text and error flag.
 */
function view(page) {
  return page.evaluate(() => {
    const status = document.querySelector("#status");
    const state = JSON.parse(JSON.stringify(globalThis.gojeLevelEditor.state()));
    delete state.terrain;
    return { ...state, status: status.textContent.trim(), error: status.classList.contains("error") };
  });
}

/**
 * Choose a file in one of the editor's file pickers and wait for the editor to report it opened.
 * @param {import("playwright").Page} page - Editor page.
 * @param {"open" | "open-library"} picker - File input ID.
 * @param {string} path - File to choose.
 * @returns {Promise<void>} Resolves once the status says Opened.
 */
async function choose(page, picker, path) {
  const [chooser] = await Promise.all([
    page.waitForEvent("filechooser", { timeout: 5_000 }),
    page.locator(`label[for="${picker}"]`).click(),
  ]);
  await page.evaluate(() => { document.querySelector("#status").textContent = ""; });
  await chooser.setFiles(path);
  await page.waitForFunction(() => document.querySelector("#status").textContent.startsWith("Opened"), null, { timeout: 8_000 });
}

/**
 * Click a button that downloads and return the file.
 * @param {import("playwright").Page} page - Editor page.
 * @param {string} button - CSS selector of the button.
 * @returns {Promise<string>} Downloaded text.
 */
async function downloadFrom(page, button) {
  const [download] = await Promise.all([page.waitForEvent("download", { timeout: 5_000 }), page.locator(button).click()]);
  return readFile(await download.path(), "utf8");
}

/**
 * Click the center of a cell.
 * @param {import("playwright").Page} page - Editor page.
 * @param {number} x - Column.
 * @param {number} y - Row.
 * @returns {Promise<void>} Resolves after release.
 */
async function clickCell(page, x, y) {
  const box = await page.locator("#board").boundingBox();
  await page.mouse.click(box.x + x * cell + cell / 2, box.y + y * cell + cell / 2);
}

/**
 * Drag with the primary button from one cell to another.
 * @param {import("playwright").Page} page - Editor page.
 * @param {[number, number]} from - Column and row to press.
 * @param {[number, number]} to - Column and row to release.
 * @returns {Promise<void>} Resolves after release.
 */
async function dragCells(page, from, to) {
  const box = await page.locator("#board").boundingBox();
  await page.mouse.move(box.x + from[0] * cell + cell / 2, box.y + from[1] * cell + cell / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + to[0] * cell + cell / 2, box.y + to[1] * cell + cell / 2, { steps: 4 });
  await page.mouse.up();
}

/**
 * Sample the 8x8 pixel center of a cell from the rendered canvas.
 * @param {import("playwright").Page} page - Editor page rendered at DPR 1.
 * @param {number} x - Column.
 * @param {number} y - Row.
 * @returns {Promise<string>} Hex digest of the sample.
 */
async function pixels(page, x, y) {
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  const frame = PNG.sync.read(await page.locator("#board").screenshot({ timeout: 3_000 }));
  const sample = Buffer.alloc(8 * 8 * 4);
  for (let row = 0; row < 8; row++) {
    const offset = ((y * cell + 8 + row) * frame.width + x * cell + 8) * 4;
    frame.data.copy(sample, row * 32, offset, offset + 32);
  }
  return sample.toString("hex");
}

/**
 * Open a page on the editor, collecting page errors and dialogs.
 * @param {import("playwright").Browser} browser - Chromium instance.
 * @param {string} url - Editor URL.
 * @returns {Promise<{page: import("playwright").Page, errors: string[], dialogs: string[]}>} The page and its logs.
 */
async function openPage(browser, url) {
  const page = await browser.newPage({ viewport: { width: 1200, height: 900 }, deviceScaleFactor: 1 });
  const errors = [];
  const dialogs = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("console", message => message.type() === "error" && errors.push(message.text()));
  page.on("dialog", dialog => {
    dialogs.push(dialog.message());
    return dialog.accept();
  });
  await page.goto(url, { timeout: 15_000 });
  return { page, errors, dialogs };
}

/**
 * Open the skirmish and check that an unchanged export is the shipped file.
 * @param {import("playwright").Page} page - Editor page.
 * @returns {Promise<void>} Resolves when the bytes match.
 */
async function openSkirmish(page) {
  await choose(page, "open", skirmishPath);
  assert.equal(await downloadFrom(page, "#export"), skirmish, "an unchanged version 2 level must export its own bytes");
}

/**
 * Undo until nothing is left and check that the export is the shipped file again.
 * @param {import("playwright").Page} page - Editor page.
 * @returns {Promise<void>} Resolves when the bytes match.
 */
async function undoAll(page) {
  while (await page.locator("#undo").isEnabled()) await page.locator("#undo").click();
  assert.equal(await downloadFrom(page, "#export"), skirmish, "undoing every edit must restore the shipped bytes");
}

/**
 * Check that a form action was refused with a message and changed nothing.
 * @param {import("playwright").Page} page - Editor page.
 * @param {RegExp} message - Expected error text.
 * @param {unknown} unchanged - Value of the part of the state that must not change.
 * @param {(state: any) => unknown} part - Selects that part of the state.
 * @returns {Promise<void>} Resolves when the check passes.
 */
async function refused(page, message, unchanged, part) {
  const v = await view(page);
  assert.ok(v.error && message.test(v.status), `expected an error matching ${message}, got ${v.status}`);
  assert.deepEqual(part(v), unchanged, "a refused action changed the level");
}

/**
 * Draw, edit, and delete surfaces, then undo, redo, and export.
 * @param {import("playwright").Page} page - Editor page.
 * @returns {Promise<void>} Resolves when every check passes.
 */
async function smokeGround(page) {
  await openSkirmish(page);
  const baseline = await pixels(page, 2, 0);

  // A flat surface by dragging, a one-way ramp by two corner clicks, and a ramp by typed cells.
  await page.locator("#ground-kind").selectOption("flat");
  await page.locator("#ground-low").fill("8");
  await page.locator("#ground").click();
  await dragCells(page, [1, 0], [3, 0]);
  let v = await view(page);
  assert.deepEqual(v.ground.map(g => [g.id, g.kind, g.x, g.y, g.w, g.h, g.low, g.high, g.oneWay]), [[1, "flat", 1, 0, 3, 1, 8, 8, false]]);
  assert.notEqual(await pixels(page, 2, 0), baseline, "a surface must be drawn on the grid");

  await page.locator("#ground-kind").selectOption("ramp_pos_x");
  await page.locator("#ground-low").fill("0");
  await page.locator("#ground-high").fill("24");
  await page.locator("#ground-oneway").check();
  await clickCell(page, 0, 6);
  assert.match((await view(page)).status, /Corner of the surface at 0, 6/);
  await clickCell(page, 3, 6);
  v = await view(page);
  assert.deepEqual(v.ground[1], { id: 2, kind: "ramp_pos_x", x: 0, y: 6, w: 4, h: 1, low: 0, high: 24, oneWay: true, layer: "" });
  assert.match(v.status, /R\+X 0→24 one-way/);

  await page.locator("#ground-kind").selectOption("ramp_neg_y");
  await page.locator("#ground-low").fill("4");
  await page.locator("#ground-high").fill("20");
  await page.locator("#ground-oneway").uncheck();
  for (const [name, value] of [["x", 6], ["y", 4], ["w", 2], ["h", 3]]) await page.locator(`#ground-${name}`).fill(String(value));
  await page.locator("#ground-add").click();
  v = await view(page);
  assert.equal(v.ground.length, 3);
  assert.equal(await page.locator("#ground-select option").nth(2).textContent(), "#3 R-Y 4→20 at 6, 4, 2 × 3 cells");

  // A refused surface says why and leaves the level alone.
  const before = v.ground;
  await page.locator("#ground-kind").selectOption("ramp_pos_x");
  await page.locator("#ground-low").fill("5");
  await page.locator("#ground-high").fill("5");
  for (const [name, value] of [["x", 0], ["y", 0], ["w", 1], ["h", 1]]) await page.locator(`#ground-${name}`).fill(String(value));
  await page.locator("#ground-add").click();
  await refused(page, /ramp needs high above low/, before, s => s.ground);
  await page.locator("#ground-kind").selectOption("flat");
  await page.locator("#ground-x").fill("9");
  await page.locator("#ground-w").fill("3");
  await page.locator("#ground-add").click();
  await refused(page, /not inside/, before, s => s.ground);

  // Edit the flat surface's height, delete the third surface, and walk history.
  await page.locator("#ground-select").selectOption("1");
  await page.locator("#ground-low").fill("16");
  await page.locator("#ground-apply").click();
  v = await view(page);
  assert.deepEqual([v.ground[0].low, v.ground[0].high], [16, 16]);
  await page.locator("#ground-select").selectOption("3");
  await page.locator("#ground-delete").click();
  assert.equal((await view(page)).ground.length, 2);
  await page.locator("#undo").click();
  assert.equal((await view(page)).ground.length, 3);
  await page.locator("#undo").click();
  assert.equal((await view(page)).ground[0].low, 8);
  await page.locator("#redo").click();
  await page.locator("#redo").click();
  v = await view(page);
  assert.deepEqual([v.ground.length, v.ground[0].low], [2, 16]);

  const exported = await downloadFrom(page, "#export");
  assert.equal(exported, skirmishV4({
    ground: `{"id": 1, "kind": "flat", "x": 1, "y": 0, "w": 3, "h": 1, "low": 16, "high": 16, "one_way": false},\n    ` +
      `{"id": 2, "kind": "ramp_pos_x", "x": 0, "y": 6, "w": 4, "h": 1, "low": 0, "high": 24, "one_way": true}`,
  }));
  await undoAll(page);
}

/**
 * Add, hide, rename, and remove layers, and put objects on them.
 * @param {import("playwright").Page} page - Editor page.
 * @returns {Promise<void>} Resolves when every check passes.
 */
async function smokeLayers(page) {
  await openSkirmish(page);
  const baseline = [await pixels(page, 4, 6), await pixels(page, 0, 0), await pixels(page, 9, 6)];

  for (const name of ["ledge", "back"]) {
    await page.locator("#layer-name").fill(name);
    await page.locator("#layer-add").click();
  }
  let v = await view(page);
  assert.deepEqual(v.layers, ["ledge", "back"]);
  for (const select of ["#layer-active", "#ground-layer", "#zone-layer"]) {
    assert.equal(await page.locator(select).inputValue(), "back", `${select} must follow the chosen layer`);
  }
  await page.locator("#layer-name").fill("Bad Name");
  await page.locator("#layer-add").click();
  await refused(page, /invalid layer name/, ["ledge", "back"], s => s.layers);

  // New placements, zones, and surfaces join the chosen layer.
  await page.locator("#add-placement").click();
  await page.locator("#placement-kind").fill("guard");
  await clickCell(page, 4, 6);
  for (const [name, value] of [["x", 8], ["y", 6], ["w", 2], ["h", 1]]) await page.locator(`#zone-${name}`).fill(String(value));
  await page.locator("#zone-add").click();
  for (const [name, value] of [["x", 0], ["y", 0], ["w", 1], ["h", 1]]) await page.locator(`#ground-${name}`).fill(String(value));
  await page.locator("#ground-kind").selectOption("flat");
  await page.locator("#ground-low").fill("8");
  await page.locator("#ground-oneway").uncheck();
  await page.locator("#ground-add").click();
  v = await view(page);
  assert.deepEqual([v.placements.at(-1).layer, v.zones.at(-1).layer, v.ground[0].layer], ["back", "back", "back"]);
  assert.equal(await page.locator("#layer-list li").first().textContent(), "Show layer ledge, 0 objects");
  assert.equal(await page.locator("#layer-list li").nth(1).textContent(), "Show layer back, 3 objects");
  const shown = [await pixels(page, 4, 6), await pixels(page, 0, 0), await pixels(page, 9, 6)];
  shown.forEach((sample, i) => assert.notEqual(sample, baseline[i], "objects on a shown layer must be drawn"));

  // Hiding is a view: nothing is drawn or hit-tested, and nothing is exported.
  await page.locator("#layer-list li").nth(1).locator("input").uncheck();
  assert.deepEqual([await pixels(page, 4, 6), await pixels(page, 0, 0), await pixels(page, 9, 6)], baseline);
  await page.locator("#placement").click();
  await clickCell(page, 4, 6);
  assert.match((await view(page)).status, /No placement at 4, 6 to move/);
  assert.equal((await view(page)).dirty, true);
  await page.locator("#layer-list li").nth(1).locator("input").check();
  assert.deepEqual([await pixels(page, 4, 6), await pixels(page, 0, 0), await pixels(page, 9, 6)], shown);

  // A layer in use cannot be removed; an unused one can; a rename follows every object.
  await page.locator("#layer-remove").click();
  await refused(page, /names layer "back"/, ["ledge", "back"], s => s.layers);
  await page.locator("#layer-active").selectOption("ledge");
  await page.locator("#layer-remove").click();
  assert.deepEqual((await view(page)).layers, ["back"]);
  await page.locator("#layer-active").selectOption("back");
  await page.locator("#layer-name").fill("rear");
  await page.locator("#layer-rename").click();
  v = await view(page);
  assert.deepEqual([v.layers, v.placements.at(-1).layer, v.zones.at(-1).layer, v.ground[0].layer], [["rear"], "rear", "rear", "rear"]);

  // Move a placement off the layer and undo it.
  await page.locator("#placement-select").selectOption("13");
  await page.locator("#layer-active").selectOption("");
  await page.locator("#layer-placement").click();
  assert.equal((await view(page)).placements.at(-1).layer, undefined);
  await page.locator("#undo").click();
  assert.equal((await view(page)).placements.at(-1).layer, "rear");

  const exported = await downloadFrom(page, "#export");
  assert.equal(exported, skirmishV4({
    placement: `{"id": 13, "kind": "guard", "x": 4, "y": 6, "layer": "rear"}`,
    zone: `{"id": 3, "kind": "deck", "role": "solid", "x": 8, "y": 6, "w": 2, "h": 1, "bottom": 0, "top": 32, "layer": "rear"}`,
    ground: `{"id": 1, "kind": "flat", "x": 0, "y": 0, "w": 1, "h": 1, "low": 8, "high": 8, "one_way": false, "layer": "rear"}`,
    layers: `"rear"`,
  }));
  await undoAll(page);
}

/**
 * Capture a region, download the library, open it in a fresh page, and stamp it into another level.
 * @param {import("playwright").Browser} browser - Chromium instance.
 * @param {string} url - Editor URL.
 * @param {string} directory - Scratch directory.
 * @returns {Promise<void>} Resolves when every check passes.
 */
async function smokePrefabs(browser, url, directory) {
  const source = await openPage(browser, url);
  const { page } = source;
  await openSkirmish(page);
  await page.locator("#layer-name").fill("ledge");
  await page.locator("#layer-add").click();
  await page.locator("#placement-kind").fill("guard");
  await page.locator("#placement-x").fill("4");
  await page.locator("#placement-y").fill("1");
  await page.locator("#placement-add").click();
  await page.locator("#ground-kind").selectOption("ramp_pos_x");
  await page.locator("#ground-low").fill("0");
  await page.locator("#ground-high").fill("16");
  await page.locator("#ground-oneway").uncheck();
  for (const [name, value] of [["x", 5], ["y", 1], ["w", 2], ["h", 1]]) await page.locator(`#ground-${name}`).fill(String(value));
  await page.locator("#ground-add").click();

  // Capture by pointer. The alarm zone runs past the rectangle, so only the deck and the new objects are taken.
  await page.locator("#prefab-name").fill("post");
  await page.locator("#capture").click();
  await dragCells(page, [4, 0], [7, 3]);
  let v = await view(page);
  assert.deepEqual(v.prefabs, [{ name: "post", width: 4, height: 4, placements: 1, zones: 1, ground: 1 }]);
  assert.equal(await page.locator("#prefab-select option").textContent(), "post: 4 × 4 cells, 1 placements, 1 zones, 1 surfaces");
  assert.equal(v.libraryDirty, true);
  await page.locator("#prefab-capture").click();
  await refused(page, /already has that name/, 1, s => s.prefabs.length);

  // Capture is one undoable action, and its undo removes the prefab again.
  await page.locator("#undo").click();
  assert.deepEqual((await view(page)).prefabs, []);
  await page.locator("#redo").click();
  assert.equal((await view(page)).prefabs.length, 1);

  const library = await downloadFrom(page, "#library-download");
  assert.equal(library, `{
  "version": 1,
  "prefabs": [
    {
      "name": "post",
      "width": 4,
      "height": 4,
      "placements": [
        {"kind": "guard", "x": 0, "y": 1, "layer": "ledge"}
      ],
      "zones": [
        {"kind": "deck", "role": "solid", "x": 2, "y": 3, "w": 2, "h": 1, "bottom": 24, "top": 32}
      ],
      "ground": [
        {"kind": "ramp_pos_x", "x": 1, "y": 1, "w": 2, "h": 1, "low": 0, "high": 16, "one_way": false, "layer": "ledge"}
      ]
    }
  ]
}
`);
  assert.equal((await view(page)).libraryDirty, false, "a downloaded library is clean");
  assert.deepEqual(source.errors, []);
  await page.close();

  // Open the library in another level and stamp it.
  const libraryPath = join(directory, "prefabs.json");
  const targetPath = join(directory, "target.json");
  await writeFile(libraryPath, library);
  await writeFile(targetPath, target);
  const second = await openPage(browser, url);
  const p = second.page;
  await choose(p, "open", targetPath);
  assert.equal(await downloadFrom(p, "#export"), target, "an unchanged version 1 level must export its own bytes");
  await choose(p, "open-library", libraryPath);
  v = await view(p);
  assert.deepEqual(v.prefabs.map(x => x.name), ["post"]);
  assert.equal(v.libraryDirty, false);
  await p.locator("#prefab-select").selectOption("post");

  // Refused stamps name the rule and leave the level and its history alone.
  for (const [x, y, message] of [[7, 0, /not inside/], [3, 1, /is blocked/]]) {
    await p.locator("#prefab-x").fill(String(x));
    await p.locator("#prefab-y").fill(String(y));
    await p.locator("#prefab-stamp").click();
    await refused(p, message, false, s => s.canUndo);
    assert.equal((await view(p)).dirty, false);
  }
  assert.equal(await downloadFrom(p, "#export"), target, "a refused stamp changed the level");

  // Stamp by pointer, undo, and redo.
  await p.locator("#stamp").click();
  await clickCell(p, 1, 0);
  v = await view(p);
  assert.match(v.status, /Stamped prefab post at 1, 0/);
  assert.deepEqual(v.layers, ["ledge"]);
  const stamped = `{
  "version": 4,
  "rows": [
    "........",
    "........",
    "...#....",
    "........",
    "........"
  ],
  "placements": [
    {"id": 7, "kind": "scout", "x": 0, "y": 0},
    {"id": 8, "kind": "guard", "x": 1, "y": 1, "layer": "ledge"}
  ],
  "zones": [
    {"id": 1, "kind": "deck", "role": "solid", "x": 3, "y": 3, "w": 2, "h": 1, "bottom": 24, "top": 32}
  ],
  "ground": [
    {"id": 1, "kind": "ramp_pos_x", "x": 2, "y": 1, "w": 2, "h": 1, "low": 0, "high": 16, "one_way": false, "layer": "ledge"}
  ],
  "layers": ["ledge"]
}
`;
  assert.equal(await downloadFrom(p, "#export"), stamped);
  await p.locator("#undo").click();
  assert.equal(await downloadFrom(p, "#export"), target, "undo must remove the whole stamp");
  await p.locator("#redo").click();
  assert.equal(await downloadFrom(p, "#export"), stamped, "redo must restore the whole stamp");

  // Removing a prefab leaves the level alone, dirties the library, and asks before a file replaces it.
  await p.locator("#prefab-remove").click();
  v = await view(p);
  assert.deepEqual([v.prefabs.length, v.libraryDirty], [0, true]);
  assert.equal(await downloadFrom(p, "#export"), stamped);
  p.removeAllListeners("dialog");
  p.once("dialog", dialog => dialog.dismiss());
  const [chooser] = await Promise.all([p.waitForEvent("filechooser"), p.locator('label[for="open-library"]').click()]);
  await chooser.setFiles(libraryPath);
  await p.waitForFunction(() => document.querySelector("#status").textContent.startsWith("Kept the current library"));
  assert.equal((await view(p)).prefabs.length, 0);
  assert.equal(await downloadFrom(p, "#library-download"), '{\n  "version": 1,\n  "prefabs": []\n}\n');
  assert.deepEqual(second.errors, []);
  await p.close();
}

/** A canonical version 6 level: one placement with props, one without. */
const propsLevel = `{
  "version": 6,
  "rows": [
    "....",
    "...."
  ],
  "placements": [
    {"id": 1, "kind": "block", "x": 1, "y": 0, "props": {"heavy": true, "hp": 4, "material": "wood"}},
    {"id": 2, "kind": "pig", "x": 3, "y": 1}
  ],
  "zones": []
}
`;

/**
 * Open a version 6 level, add a placement, and check that every export keeps the props byte for byte.
 * @param {import("playwright").Page} page - Editor page.
 * @param {string} directory - Scratch directory for the level file.
 * @returns {Promise<void>} Resolves when every check passes.
 */
async function smokeProps(page, directory) {
  const path = join(directory, "props.json");
  await writeFile(path, propsLevel);
  await choose(page, "open", path);
  assert.equal(await downloadFrom(page, "#export"), propsLevel, "an unchanged version 6 level must export its own bytes");
  await page.locator("#placement-kind").fill("crate");
  await page.locator("#placement-x").fill("0");
  await page.locator("#placement-y").fill("1");
  await page.locator("#placement-add").click();
  assert.equal((await view(page)).error, false, "adding a placement to a version 6 level was refused");
  const added = propsLevel.replace('\n  ],\n  "zones"', ',\n    {"id": 3, "kind": "crate", "x": 0, "y": 1}\n  ],\n  "zones"');
  assert.equal(await downloadFrom(page, "#export"), added, "an edit must keep the props and the version");
  await page.locator("#undo").click();
  assert.equal(await downloadFrom(page, "#export"), propsLevel, "undo must restore the version 6 level");
  // A version 7 level keeps the props of the level itself, last in the file.
  const rootPropsLevel = propsLevel.replace("\"version\": 6", "\"version\": 7").replace("\n}\n", ",\n  \"props\": {\"par\": 3, \"title\": \"Warm up\"}\n}\n");
  const rootPath = join(directory, "root-props.json");
  await writeFile(rootPath, rootPropsLevel);
  await choose(page, "open", rootPath);
  assert.equal(await downloadFrom(page, "#export"), rootPropsLevel, "an unchanged version 7 level must export its own bytes");
  await page.locator("#placement-kind").fill("crate");
  await page.locator("#placement-x").fill("0");
  await page.locator("#placement-y").fill("1");
  await page.locator("#placement-add").click();
  await page.locator("#undo").click();
  assert.equal(await downloadFrom(page, "#export"), rootPropsLevel, "undo must restore the version 7 level");
}

const phases = process.argv[2] ?? "all";
if (process.argv.length > 3 || !["ground", "layers", "prefabs", "props", "all"].includes(phases)) {
  throw new Error("Usage: node scripts/smoke-level-v4.mjs [ground | layers | prefabs | props | all]");
}

const server = await serveLevelEditor(0);
const directory = await mkdtemp(join(tmpdir(), "goje-level-v4-"));
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const url = `http://127.0.0.1:${server.address().port}/`;
    for (const [name, run] of /** @type {[string, (page: import("playwright").Page) => Promise<void>][]} */ ([
      ["ground", smokeGround], ["layers", smokeLayers],
    ])) {
      if (phases !== "all" && phases !== name) continue;
      const { page, errors } = await openPage(browser, url);
      await run(page);
      assert.deepEqual(errors, []);
      await page.close();
      console.log(`Level builder ${name} smoke passed`);
    }
    if (phases === "all" || phases === "props") {
      const { page, errors } = await openPage(browser, url);
      await smokeProps(page, directory);
      assert.deepEqual(errors, []);
      await page.close();
      console.log("Level builder props smoke passed");
    }
    if (phases === "all" || phases === "prefabs") {
      await smokePrefabs(browser, url, directory);
      console.log("Level builder prefabs smoke passed");
    }
  } finally {
    await browser.close();
  }
} finally {
  await rm(directory, { recursive: true, force: true });
  await promisify(server.close.bind(server))();
}
