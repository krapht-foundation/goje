/** @file Verify the Pixel Art Maker's editing, layers, timeline, palette, playback, project files, and sheet export in Chromium. */

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

import { chromium } from "playwright";
import { PNG } from "pngjs";

import { servePixelArt } from "./pixel-art-server.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const go = process.env.GO ?? "go";
const blue = [56, 107, 176, 255];
const accent = [222, 122, 66, 255];
const clear = [0, 0, 0, 0];
// The colors of the layered sprite: red-ish A, green B, and A after its swatch is recolored.
const A = [216, 58, 58, 255];
const B = [63, 163, 77, 255];
const A2 = [42, 111, 219, 255];

/**
 * Inspect rendered canvas pixels without writing app state.
 * @param {import("playwright").Page} page - Running editor.
 * @param {string} selector - Canvas selector.
 * @param {number} x - Pixel column.
 * @param {number} y - Pixel row.
 * @returns {Promise<number[]>} RGBA channels.
 */
function pixel(page, selector, x, y) {
  return page.locator(selector).evaluate((canvas, [column, row]) =>
    Array.from(canvas.getContext("2d").getImageData(column, row, 1, 1).data), [x, y]);
}

/**
 * Read a whole canvas backing store without writing app state.
 * @param {import("playwright").Page} page - Running editor.
 * @param {string} selector - Canvas selector.
 * @returns {Promise<Buffer>} Packed RGBA rows.
 */
async function canvasData(page, selector) {
  return Buffer.from(await page.locator(selector).evaluate(canvas =>
    Array.from(canvas.getContext("2d").getImageData(0, 0, canvas.width, canvas.height).data)));
}

/**
 * Build packed RGBA rows from a list of painted pixels.
 * @param {number} width - Image width.
 * @param {number} height - Image height.
 * @param {[number, number, number[]][]} cells - Column, row, and color of each opaque pixel.
 * @returns {Buffer} Packed RGBA rows, transparent elsewhere.
 */
function flat(width, height, cells) {
  const data = Buffer.alloc(width * height * 4);
  for (const [x, y, rgba] of cells) data.set(rgba, (y * width + x) * 4);
  return data;
}

/**
 * Measure from an edit action until the 1× preview shows the edited pixel.
 * @param {import("playwright").Page} page - Running editor.
 * @param {() => Promise<void>} action - Real input that edits one pixel.
 * @param {number} x - Edited pixel column.
 * @param {number} y - Edited pixel row.
 * @param {number[]} rgba - Expected preview channels.
 * @returns {Promise<number>} Elapsed milliseconds, including input dispatch.
 */
async function previewed(page, action, x, y, rgba) {
  const start = performance.now();
  await action();
  await page.waitForFunction(([column, row, want]) => {
    const data = document.querySelector("#native").getContext("2d").getImageData(column, row, 1, 1).data;
    return want.every((value, i) => data[i] === value);
  }, [x, y, rgba], { polling: "raf" });
  return Math.round((performance.now() - start) * 10) / 10;
}

/**
 * Click Download sheet and clips and collect the two files the browser receives.
 * @param {import("playwright").Page} page - Running editor with downloads enabled.
 * @returns {Promise<{name: string, png: Buffer, json: Buffer, image: PNG, clips: any, ms: number}>} Exact bytes and decoded views.
 */
async function sheet(page) {
  const start = performance.now();
  const pngDownload = page.waitForEvent("download", event => event.suggestedFilename().endsWith(".png"));
  const jsonDownload = page.waitForEvent("download", event => event.suggestedFilename().endsWith(".json"));
  await page.getByRole("button", { name: "Download sheet and clips", exact: true }).click();
  const [png, json] = await Promise.all([pngDownload, jsonDownload]);
  const ms = Math.round((performance.now() - start) * 10) / 10;
  const stem = png.suggestedFilename().replace(/\.png$/, "");
  assert.equal(json.suggestedFilename(), `${stem}.json`, "the two downloads share a name");
  const bytes = await readFile(await png.path());
  const text = await readFile(await json.path());
  return { name: stem, png: bytes, json: text, image: PNG.sync.read(bytes), clips: JSON.parse(text.toString("utf8")), ms };
}

/**
 * Click Download project and return the exact file.
 * @param {import("playwright").Page} page - Running editor with downloads enabled.
 * @returns {Promise<{name: string, bytes: Buffer}>} File name and bytes.
 */
async function project(page) {
  const [event] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Download project", exact: true }).click()]);
  return { name: event.suggestedFilename(), bytes: await readFile(await event.path()) };
}

/**
 * Select a file through one of the editor's file inputs.
 * @param {import("playwright").Page} page - Running editor.
 * @param {string} name - Displayed file name.
 * @param {Buffer} buffer - File bytes.
 * @param {string} [input] - File input selector.
 * @returns {Promise<void>} Resolves when the input accepts the file.
 */
function choose(page, name, buffer, input = "#file") {
  return page.locator(input).setInputFiles({ name, mimeType: name.endsWith(".json") ? "application/json" : "image/png", buffer });
}

/**
 * Wait for the status line to change after an action.
 * @param {import("playwright").Page} page - Running editor.
 * @param {() => Promise<void>} action - Action expected to report a new status.
 * @returns {Promise<string>} New status text.
 */
async function statusAfter(page, action) {
  const before = await page.locator("#status").textContent();
  await action();
  await page.waitForFunction(previous => document.querySelector("#status").textContent !== previous, before);
  return page.locator("#status").textContent();
}

/**
 * Create a blank project through the labeled size inputs and New project button.
 * @param {import("playwright").Page} page - Running editor without unsaved changes.
 * @param {number} width - Canvas width.
 * @param {number} height - Canvas height.
 * @returns {Promise<void>} Resolves when the editor reports the new project.
 */
async function newProject(page, width, height) {
  await page.locator("#width").fill(String(width));
  await page.locator("#height").fill(String(height));
  const status = await statusAfter(page, () => page.getByRole("button", { name: "New project", exact: true }).click());
  assert.match(status, /Created/);
  assert.match(status, new RegExp(`${width}\\D+${height}`));
  assert.equal(await page.locator("#dirty").textContent(), "Saved");
  for (const selector of ["#art", "#native"]) {
    assert.deepEqual(await page.locator(selector).evaluate(canvas => [canvas.width, canvas.height]), [width, height]);
  }
  assert.equal(await page.locator("#undo").isDisabled(), true);
  assert.equal(await page.locator("#redo").isDisabled(), true);
}

/**
 * Return a mouse mover for cell centers, or coordinates outside the canvas, on the grid.
 * @param {import("playwright").Page} page - Running editor.
 * @param {number} width - Canvas width.
 * @param {number} height - Canvas height.
 * @returns {(x: number, y: number) => Promise<void>} Single-sample mouse move.
 */
function pointer(page, width, height) {
  return async (x, y) => {
    // The panels above the grid can scroll it away, so measure it at every sample.
    await page.locator("#grid").scrollIntoViewIfNeeded();
    const box = await page.locator("#grid").boundingBox();
    assert.ok(box);
    await page.mouse.move(box.x + box.width * (x + 0.5) / width, box.y + box.height * (y + 0.5) / height);
  };
}

/**
 * Paint single pixels with the pencil on the active cel.
 * @param {import("playwright").Page} page - Running editor.
 * @param {number} width - Canvas width.
 * @param {number} height - Canvas height.
 * @param {string} hex - Pencil color.
 * @param {[number, number][]} cells - Pixel columns and rows.
 * @returns {Promise<void>} Resolves after every click.
 */
async function paint(page, width, height, hex, cells) {
  await page.locator("#pencil").click();
  await page.locator("#color").fill(hex);
  const move = pointer(page, width, height);
  for (const [x, y] of cells) {
    await move(x, y);
    await page.mouse.down();
    await page.mouse.up();
  }
}

/**
 * Author a small non-square canvas and check history, protection, downloads, and reopen.
 * @param {import("playwright").Page} page - Isolated test page with downloads enabled.
 * @param {string[]} unexpected - Messages of dialogs the editor should not have shown.
 * @param {{accept: boolean, resolve: (message: string) => void}[]} answers - Pending dialog answers.
 * @returns {Promise<{sheet: string, edit_to_preview_ms: number, download_ms: number}>} Workflow timings.
 */
async function small(page, unexpected, answers) {
  const width = 24;
  const height = 12;
  const button = /** @param {string} id - Button element id. */ id => page.locator(`#${id}`);
  const grid = page.locator("#grid");
  const dirty = page.locator("#dirty");
  /**
   * Answer the next replacement prompt.
   * @param {boolean} accept - Whether to discard unsaved changes.
   * @returns {Promise<string>} Prompt text.
   */
  const prompt = accept => new Promise(resolve => answers.push({ accept, resolve }));

  await newProject(page, width, height);
  assert.ok((await canvasData(page, "#art")).every(value => value === 0), "new project is transparent");
  assert.equal(await page.locator("#layers li").count(), 1);
  assert.equal(await page.locator("#clips li").count(), 1);
  assert.equal(await page.locator("#frames li").count(), 1);
  const gridBox = await grid.boundingBox();
  assert.ok(gridBox);
  assert.ok(Math.abs(gridBox.width / gridBox.height - width / height) < 0.05, "grid keeps the canvas aspect");
  assert.equal(await page.locator("#native").isVisible(), true);
  assert.deepEqual(await page.locator("#native").evaluate(canvas => [canvas.clientWidth, canvas.clientHeight]), [width, height]);

  // Keyboard: paint (2, 1) and (3, 1), then erase (2, 1) to transparent.
  await button("pencil").click();
  await page.locator("#color").fill("#386bb0");
  await grid.focus();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowDown");
  assert.match(await page.locator("#coordinate").textContent(), /2\D+1/);
  const edit_to_preview_ms = await previewed(page, () => page.keyboard.press("Enter"), 2, 1, blue);
  assert.deepEqual(await pixel(page, "#art", 2, 1), blue);
  assert.equal(await dirty.textContent(), "Unsaved changes");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  await button("eraser").click();
  await grid.focus();
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.press("Enter");
  assert.deepEqual(await pixel(page, "#art", 2, 1), clear);
  assert.deepEqual(await pixel(page, "#art", 3, 1), blue);

  // Pointer: each move is one sample, so painted gaps prove interpolation.
  await button("pencil").click();
  await page.locator("#color").fill("#de7a42");
  const move = pointer(page, width, height);
  await move(3, 5);
  await page.mouse.down();
  await move(20, 5);
  await move(20, 9);
  await move(30, 9);
  await move(30, 2);
  await move(22, 2);
  await page.mouse.up();
  assert.deepEqual(await pixel(page, "#art", 12, 5), accent, "stroke interpolates inside the grid");
  assert.deepEqual(await pixel(page, "#art", 20, 7), accent);
  assert.deepEqual(await pixel(page, "#art", 23, 9), clear, "leaving the grid breaks interpolation");
  assert.deepEqual(await pixel(page, "#art", 22, 3), clear, "re-entering does not join the outside path");
  assert.deepEqual(await pixel(page, "#art", 22, 2), accent);
  // Escape must roll back the in-flight stroke instead of adding undo history.
  await move(2, 10);
  await page.mouse.down();
  await move(8, 10);
  await page.keyboard.press("Escape");
  await page.mouse.up();
  assert.deepEqual(await pixel(page, "#art", 5, 10), clear, "cancel rolls back the whole stroke");
  await button("eraser").click();
  await move(10, 5);
  await page.mouse.down();
  await move(14, 5);
  await page.mouse.up();
  assert.deepEqual(await pixel(page, "#art", 12, 5), clear, "pointer eraser clears to transparent");

  await button("undo").click();
  assert.deepEqual(await pixel(page, "#art", 12, 5), accent, "undo restores the whole erase stroke");
  assert.deepEqual(await pixel(page, "#art", 10, 5), accent);
  await button("redo").click();
  assert.deepEqual(await pixel(page, "#art", 12, 5), clear);
  assert.deepEqual(await canvasData(page, "#native"), await canvasData(page, "#art"), "1× preview matches the art");

  const expected = new PNG({ width, height });
  expected.data.set(blue, (1 * width + 3) * 4);
  for (let x = 3; x <= 20; x++) if (x < 10 || x > 14) expected.data.set(accent, (5 * width + x) * 4);
  for (let y = 6; y <= 9; y++) expected.data.set(accent, (y * width + 20) * 4);
  expected.data.set(accent, (2 * width + 22) * 4);
  assert.deepEqual(await canvasData(page, "#art"), expected.data);

  // Rejected imports neither prompt nor replace the dirty project.
  const tooWide = PNG.sync.write(new PNG({ width: 513, height: 1 }));
  assert.doesNotMatch(await statusAfter(page, () => choose(page, "bad.png", Buffer.from("not a PNG"))), /Opened/);
  assert.match(await statusAfter(page, () => choose(page, "huge.png", Buffer.alloc(1_048_577))), /bytes/);
  assert.doesNotMatch(await statusAfter(page, () => choose(page, "wide.png", tooWide)), /Opened/);
  assert.doesNotMatch(await statusAfter(page, () => choose(page, "bad.json", Buffer.from("{}"))), /Opened/);
  assert.match(await statusAfter(page, () => choose(page, "huge.json", Buffer.alloc(8 * 1024 * 1024 + 1))), /bytes/);
  assert.match(await statusAfter(page, () => page.locator("#file").setInputFiles({ name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("x") })), /\.png.*\.json/);
  assert.deepEqual(unexpected, [], "rejected imports do not prompt");
  assert.deepEqual(await canvasData(page, "#art"), expected.data, "rejected imports keep the artwork");
  assert.equal(await dirty.textContent(), "Unsaved changes");

  // Dismissed valid replacements keep artwork and history.
  const source = new PNG({ width: 5, height: 3 });
  source.data.set([255, 0, 0, 127], (2 * 5 + 1) * 4);
  const fixture = PNG.sync.write(source);
  const [openPrompt] = await Promise.all([prompt(false), choose(page, "source.png", fixture)]);
  assert.match(openPrompt, /Discard unsaved changes/);
  const [newPrompt] = await Promise.all([prompt(false), button("new").click()]);
  assert.match(newPrompt, /Discard unsaved changes/);
  assert.deepEqual(await canvasData(page, "#art"), expected.data, "dismissed replacements keep the artwork");
  assert.equal(await dirty.textContent(), "Unsaved changes");
  await button("undo").click();
  assert.deepEqual(await pixel(page, "#art", 12, 5), accent, "history survives dismissed replacements");
  await button("redo").click();

  // The sheet export is a game asset: it contains only authored pixels and does not save the project.
  const exported = await sheet(page);
  assert.equal(exported.name, "sprite");
  assert.equal(exported.image.width, width);
  assert.equal(exported.image.height, height);
  assert.deepEqual(exported.image.data, expected.data, "export contains only authored pixels");
  assert.deepEqual(exported.clips.clips.map(( /** @type {{name: string}} */ c) => c.name), ["main"]);
  assert.equal(await dirty.textContent(), "Unsaved changes", "a sheet download does not mark the project saved");
  const saved = await project(page);
  assert.equal(saved.name, "sprite.goje-art.json");
  assert.equal(await dirty.textContent(), "Saved", "a project download marks the project saved");

  // Reopen the sheet PNG; a saved project opens without a prompt, as a plain PNG with one layer and frame.
  assert.ok((await statusAfter(page, () => choose(page, "sprite.png", exported.png))).includes("Opened sprite.png"));
  assert.deepEqual(unexpected, []);
  assert.deepEqual(await canvasData(page, "#art"), expected.data, "reopened download has no guide or preview pixels");
  assert.equal(await dirty.textContent(), "Saved");
  assert.equal(await button("undo").isDisabled(), true);
  assert.equal(await page.locator("#layers li").count(), 1);
  assert.equal(await page.locator("#clips li").count(), 1);
  assert.equal(await page.locator("#frames li").count(), 1);

  // An accepted replacement swaps in the imported pixels, alpha included.
  await button("pencil").click();
  await grid.focus();
  await page.keyboard.press("Enter");
  assert.equal(await dirty.textContent(), "Unsaved changes");
  const [acceptPrompt] = await Promise.all([prompt(true), choose(page, "source.png", fixture)]);
  assert.match(acceptPrompt, /Discard unsaved changes/);
  await page.locator("#status", { hasText: "Opened source.png" }).waitFor();
  assert.deepEqual(await page.locator("#art").evaluate(canvas => [canvas.width, canvas.height]), [5, 3]);
  assert.deepEqual(await pixel(page, "#art", 1, 2), [255, 0, 0, 127]);
  assert.equal(await dirty.textContent(), "Saved");
  return { sheet: `${width}x${height}`, edit_to_preview_ms, download_ms: exported.ms };
}

/**
 * Edit and download the largest canvas.
 * @param {import("playwright").Page} page - Isolated test page with downloads enabled.
 * @returns {Promise<{sheet: string, edit_to_preview_ms: number, download_ms: number}>} Workflow timings.
 */
async function large(page) {
  const size = 512;
  await newProject(page, size, size);
  await page.locator("#pencil").click();
  await page.locator("#color").fill("#de7a42");
  await page.locator("#grid").focus();
  const edit_to_preview_ms = await previewed(page, () => page.keyboard.press("Enter"), 0, 0, accent);
  // Keep the stroke in the grid's top-left corner, which is in view at any zoom.
  await page.locator("#grid").evaluate(grid => grid.scrollIntoView({ block: "start", inline: "start" }));
  const move = pointer(page, size, size);
  await move(1, 3);
  await page.mouse.down();
  await move(8, 3);
  await page.mouse.up();
  assert.deepEqual(await pixel(page, "#native", 5, 3), accent);

  const saved = await sheet(page);
  assert.equal(saved.image.width, size);
  assert.equal(saved.image.height, size);
  const at = /** @param {number} x - Column. @param {number} y - Row. */ (x, y) => Array.from(saved.image.data.subarray((y * size + x) * 4, (y * size + x) * 4 + 4));
  assert.deepEqual(at(0, 0), accent);
  assert.deepEqual(at(5, 3), accent);
  assert.deepEqual(at(size - 1, size - 1), clear, "untouched pixels stay transparent");
  return { sheet: `${size}x${size}`, edit_to_preview_ms, download_ms: saved.ms };
}

/**
 * Check the downloaded sheet against the intended frames, and with the Go decoder.
 * @param {Awaited<ReturnType<typeof sheet>>} got - Downloaded sheet and clips.
 * @param {number[][]} colors - The colors A for this check: [A, B] as RGBA.
 * @returns {Promise<void>} Resolves after the comparison and spritecheck.
 */
async function expectSheet(got, colors) {
  const [a, b] = colors;
  const frames = [
    flat(6, 4, [[1, 1, a], [2, 1, b], [3, 2, b]]),
    flat(6, 4, [[4, 3, a]]),
    flat(6, 4, [[0, 0, b]]),
  ];
  const expected = new PNG({ width: 18, height: 4 });
  frames.forEach((data, i) => {
    for (let row = 0; row < 4; row++) data.copy(expected.data, (row * 18 + i * 6) * 4, row * 6 * 4, (row + 1) * 6 * 4);
  });
  assert.deepEqual([got.image.width, got.image.height], [18, 4]);
  assert.deepEqual(got.image.data, expected.data, "the sheet holds the flattened frames side by side");
  const rect = (/** @type {number} */ x, /** @type {number} */ ticks) => ({ x, y: 0, width: 6, height: 4, pivotX: 3, pivotY: 4, ticks });
  // The copied walk frame is identical to its source, so it shares the source's rectangle.
  assert.deepEqual(got.clips, {
    version: 1,
    clips: [
      { name: "main", frames: [rect(0, 30), rect(6, 60)] },
      { name: "walk", frames: [rect(12, 12), rect(12, 12)] },
    ],
  });
  const scratch = await mkdtemp(join(root, ".build", "pixel-art-smoke."));
  try {
    await writeFile(join(scratch, "sheet.png"), got.png);
    await writeFile(join(scratch, "sheet.json"), got.json);
    const check = execFileSync(go, ["run", "./cmd/spritecheck", join(scratch, "sheet.png"), join(scratch, "sheet.json")], { cwd: root, encoding: "utf8" });
    assert.match(check, /valid sprite sheet \(18 × 4 pixels\)/);
  } finally {
    await rm(scratch, { recursive: true, force: true });
  }
}

/**
 * Author a layered, animated sprite with every panel and check each result.
 * @param {import("playwright").Page} page - Isolated test page with downloads enabled.
 * @param {string[]} unexpected - Messages of dialogs the editor should not have shown.
 * @param {{accept: boolean, resolve: (message: string) => void}[]} answers - Pending dialog answers.
 * @returns {Promise<void>} Resolves when every check passed.
 */
async function authoring(page, unexpected, answers) {
  const width = 6;
  const height = 4;
  const dirty = page.locator("#dirty");
  const click = (/** @type {string} */ id) => page.locator(`#${id}`).click();
  const texts = (/** @type {string} */ selector) => page.locator(selector).allTextContents();
  const art = (/** @type {number} */ x, /** @type {number} */ y) => pixel(page, "#art", x, y);
  const preview = (/** @type {number} */ x, /** @type {number} */ y) => pixel(page, "#native", x, y);
  const setTicks = async (/** @type {string} */ value) => {
    await page.locator("#ticks").fill(value);
    await page.locator("#ticks").press("Enter");
  };
  const error = () => page.locator("#status[data-error]").count();

  await newProject(page, width, height);
  await page.locator("#name").fill("walker");

  // Layers: rename, add, remove, paint, hide, and reorder.
  await page.locator("#layer-name").fill("body");
  await click("rename-layer");
  assert.deepEqual(await texts("#layers li button"), ["body"]);
  await paint(page, width, height, "#d83a3a", [[1, 1], [2, 1]]);
  await page.locator("#layer-name").fill("tmp");
  await click("add-layer");
  assert.deepEqual(await texts("#layers li button"), ["tmp", "body"], "layers are listed top first");
  await click("remove-layer");
  assert.deepEqual(await texts("#layers li button"), ["body"]);
  await page.locator("#layer-name").fill("shadow");
  await click("add-layer");
  assert.deepEqual(await texts("#layers li button"), ["shadow", "body"]);
  await paint(page, width, height, "#3fa34d", [[2, 1], [3, 2]]);
  assert.deepEqual(await art(1, 1), A);
  assert.deepEqual(await art(2, 1), B, "the top layer covers the lower one");
  assert.deepEqual(await art(3, 2), B);
  assert.deepEqual(await canvasData(page, "#native"), await canvasData(page, "#art"));

  await page.locator("#layer-visible-1").uncheck();
  assert.deepEqual(await art(2, 1), A, "a hidden layer leaves the view");
  assert.deepEqual(await art(3, 2), clear);
  assert.deepEqual(await preview(3, 2), clear, "a hidden layer leaves the 1× preview");
  let got = await sheet(page);
  assert.deepEqual(got.image.data, flat(6, 4, [[1, 1, A], [2, 1, A]]), "a hidden layer leaves the export");
  await page.locator("#layer-visible-1").check();
  assert.deepEqual(await art(3, 2), B);

  await click("layer-down");
  assert.deepEqual(await texts("#layers li button"), ["body", "shadow"]);
  assert.deepEqual(await art(2, 1), A, "reordering changes which pixel shows");
  got = await sheet(page);
  assert.deepEqual(got.image.data, flat(6, 4, [[1, 1, A], [2, 1, A], [3, 2, B]]), "reordering changes the export");
  await click("layer-up");
  assert.deepEqual(await texts("#layers li button"), ["shadow", "body"]);
  assert.deepEqual(await art(2, 1), B);
  await page.locator("#layer-0").click();
  assert.equal(await page.locator("#layer-0").getAttribute("aria-pressed"), "true");
  await page.locator("#layer-1").click();

  // Timeline: frames, durations, moving, copying, and removing.
  await click("add-frame");
  assert.equal(await page.locator("#frames li").count(), 2);
  assert.deepEqual(await art(2, 1), clear, "a new frame is transparent");
  await paint(page, width, height, "#d83a3a", [[4, 3]]);
  await setTicks("60");
  await page.locator("#frame-0").click();
  assert.deepEqual(await art(2, 1), B);
  await setTicks("30");
  assert.deepEqual(await texts("#frames li button"), ["Frame 1 (30 ticks)", "Frame 2 (60 ticks)"]);
  await page.locator("#frame-1").click();
  await click("frame-left");
  assert.deepEqual(await texts("#frames li button"), ["Frame 1 (60 ticks)", "Frame 2 (30 ticks)"]);
  await click("frame-right");
  assert.deepEqual(await texts("#frames li button"), ["Frame 1 (30 ticks)", "Frame 2 (60 ticks)"]);
  await setTicks("0");
  assert.equal(await error(), 1, "an invalid duration is refused as text");
  assert.equal(await page.locator("#ticks").inputValue(), "60");

  await page.locator("#clip-name").fill("walk");
  await click("add-clip");
  assert.deepEqual(await texts("#clips li button"), ["main", "walk"]);
  assert.equal(await page.locator("#frames li").count(), 1);
  await paint(page, width, height, "#3fa34d", [[0, 0]]);
  await setTicks("12");
  await click("copy-frame");
  assert.equal(await page.locator("#frames li").count(), 2);
  await click("add-frame");
  assert.equal(await page.locator("#frames li").count(), 3);
  await click("remove-frame");
  assert.equal(await page.locator("#frames li").count(), 2);
  await click("clip-up");
  assert.deepEqual(await texts("#clips li button"), ["walk", "main"]);
  await click("clip-down");
  assert.deepEqual(await texts("#clips li button"), ["main", "walk"]);
  await page.locator("#clip-name").fill("tmp");
  await click("add-clip");
  await click("remove-clip");
  assert.deepEqual(await texts("#clips li button"), ["main", "walk"]);
  await page.locator("#pivot-x").fill("3");
  await page.locator("#pivot-x").press("Enter");
  await page.locator("#pivot-y").fill("4");
  await page.locator("#pivot-y").press("Enter");
  assert.equal(await error(), 0, "accepted edits clear the error");

  // Playback: the active clip loops in the 1× preview on a deterministic page clock, and edits wait.
  await page.locator("#clip-0").click();
  await page.locator("#frame-0").click();
  const before = await canvasData(page, "#art");
  await page.clock.install();
  await page.clock.pauseAt(await page.evaluate(() => Date.now() + 1000));
  await page.locator("#play").press("Enter");
  assert.equal(await page.locator("#play").textContent(), "Stop");
  assert.equal(await page.locator("#color").isDisabled(), true, "playing pauses editing");
  await page.clock.runFor(250);
  assert.deepEqual(await preview(1, 1), A, "the first frame shows for its 30 ticks");
  assert.equal(await page.locator("#playhead").textContent(), "Frame 1 of 2");
  await page.clock.runFor(500);
  assert.deepEqual(await preview(4, 3), A, "the second frame follows after 500 ms");
  assert.deepEqual(await preview(1, 1), clear);
  await page.clock.runFor(500);
  assert.deepEqual(await preview(4, 3), A, "the second frame lasts 60 ticks");
  await page.clock.runFor(500);
  assert.deepEqual(await preview(1, 1), A, "the clip loops");
  assert.deepEqual(await canvasData(page, "#art"), before, "playback leaves the grid on the active frame");
  await page.locator("#play").press("Enter");
  await page.clock.resume();
  assert.equal(await page.locator("#play").textContent(), "Play");
  assert.equal(await page.locator("#color").isDisabled(), false);
  assert.equal(await dirty.textContent(), "Unsaved changes");
  assert.deepEqual(await canvasData(page, "#native"), before, "stopping restores the active frame");

  // Onion skin: neighbors tint the grid, and neither the 1× preview nor the export.
  await page.locator("#frame-1").click();
  await page.locator("#onion").selectOption("1");
  const previous = await art(1, 1);
  assert.ok(previous[0] > 240 && previous[1] < 10 && previous[2] < 10 && previous[3] >= 60 && previous[3] <= 68, `previous frame is a faint red: ${previous}`);
  assert.deepEqual(await art(4, 3), A, "the active frame draws over the neighbors");
  assert.deepEqual(await preview(1, 1), clear, "the 1× preview has no onion skin");
  await page.locator("#frame-0").click();
  const next = await art(4, 3);
  assert.ok(next[1] > 240 && next[0] < 10 && next[2] < 10 && next[3] >= 60 && next[3] <= 68, `next frame is a faint green: ${next}`);
  assert.deepEqual(await art(1, 1), A);
  assert.deepEqual(await preview(4, 3), clear);
  await page.locator("#clip-1").click();
  assert.deepEqual(await art(1, 1), clear, "neighbors come from the active clip only");
  await page.locator("#clip-0").click();
  got = await sheet(page);
  await expectSheet(got, [A, B]);
  await page.locator("#onion").selectOption("0");

  // Palette: fill from the artwork, change, add, remove, fill from a PNG, and download.
  const swatches = () => page.locator("#palette button").evaluateAll(buttons => buttons.map(b => b.getAttribute("aria-label")));
  await click("fill-artwork");
  assert.deepEqual(await swatches(), ["#d83a3a", "#3fa34d"]);
  await click("replace-swatch");
  assert.equal(await error(), 1, "replacing needs a selected swatch");
  await page.locator("#swatch-0").click();
  assert.equal(await page.locator("#color").inputValue(), "#d83a3a", "choosing a swatch sets the ink");
  await page.locator("#color").fill("#2a6fdb");
  await click("replace-swatch");
  assert.deepEqual(await swatches(), ["#2a6fdb", "#3fa34d"]);
  await page.locator("#clip-0").click();
  await page.locator("#frame-0").click();
  assert.deepEqual(await art(1, 1), A2, "the replaced swatch recolors painted pixels");
  assert.deepEqual(await art(2, 1), B);
  await page.locator("#frame-1").click();
  assert.deepEqual(await art(4, 3), A2, "and recolors them on every frame");
  await page.locator("#color").fill("#ffffff");
  await click("add-swatch");
  assert.deepEqual(await swatches(), ["#2a6fdb", "#3fa34d", "#ffffff"]);
  await page.locator("#swatch-2").click();
  await click("remove-swatch");
  assert.deepEqual(await swatches(), ["#2a6fdb", "#3fa34d"]);
  assert.deepEqual(await art(4, 3), A2, "removing a swatch keeps pixels");
  await page.locator("#swatch-0").click();
  await page.locator("#color").fill("#3fa34d");
  const refused = await statusAfter(page, () => click("replace-swatch"));
  assert.ok(refused.length > 0);
  assert.equal(await error(), 1, "recoloring to an existing swatch is refused");
  assert.deepEqual(await swatches(), ["#2a6fdb", "#3fa34d"]);

  const [palettePNG] = await Promise.all([
    page.waitForEvent("download").then(async event => ({ name: event.suggestedFilename(), bytes: await readFile(await event.path()) })),
    click("download-palette"),
  ]);
  assert.equal(palettePNG.name, "walker-palette.png");
  const strip = PNG.sync.read(palettePNG.bytes);
  assert.deepEqual([strip.width, strip.height], [2, 1]);
  assert.deepEqual(Array.from(strip.data), [...A2, ...B], "the palette PNG is one pixel for each swatch");
  assert.equal(await dirty.textContent(), "Unsaved changes");

  const source = new PNG({ width: 5, height: 1 });
  source.data.set([0x11, 0x22, 0x33, 255, 0x11, 0x22, 0x33, 255, 9, 9, 9, 0, 0x44, 0x55, 0x66, 255, 0x77, 0x88, 0x99, 255]);
  await choose(page, "colors.png", PNG.sync.write(source), "#palette-file");
  await page.locator("#status", { hasText: "Filled the palette from colors.png" }).waitFor();
  assert.deepEqual(await swatches(), ["#112233", "#445566", "#778899"], "a palette PNG fills unique opaque colors in order");
  await click("fill-artwork");
  assert.deepEqual(await swatches(), ["#2a6fdb", "#3fa34d"]);
  await page.locator("#clip-0").click();
  await page.locator("#frame-0").click();
  got = await sheet(page);
  await expectSheet(got, [A2, B]);

  // Project file: save, reopen, and get the same document, then replace unsaved work only on request.
  const saved = await project(page);
  assert.equal(saved.name, "walker.goje-art.json");
  assert.equal(await dirty.textContent(), "Saved");
  const layerState = () => page.locator("#layers li").evaluateAll(items => items.map(item => [item.querySelector("button").textContent, item.querySelector("input").checked]));
  const frameTexts = async () => ({ clips: await texts("#clips li button"), frames: await texts("#frames li button") });
  const snapshot = { layers: await layerState(), palette: await swatches(), timeline: await frameTexts(), sheet: got };
  await newProject(page, 2, 2);
  await paint(page, 2, 2, "#386bb0", [[0, 0]]);
  assert.equal(await dirty.textContent(), "Unsaved changes");
  const [dismissed] = await Promise.all([new Promise(resolve => answers.push({ accept: false, resolve })), choose(page, saved.name, saved.bytes)]);
  assert.match(dismissed, /Discard unsaved changes/);
  assert.deepEqual(await page.locator("#art").evaluate(canvas => [canvas.width, canvas.height]), [2, 2], "a dismissed project open keeps the work");
  const [accepted] = await Promise.all([new Promise(resolve => answers.push({ accept: true, resolve })), choose(page, saved.name, saved.bytes)]);
  assert.match(accepted, /Discard unsaved changes/);
  await page.locator("#status", { hasText: `Opened ${saved.name}` }).waitFor();
  assert.equal(await page.locator("#name").inputValue(), "walker", "the name comes from the opened file");
  assert.equal(await dirty.textContent(), "Saved");
  assert.deepEqual(await layerState(), snapshot.layers);
  assert.deepEqual(await swatches(), snapshot.palette);
  assert.deepEqual(await frameTexts(), snapshot.timeline);
  const again = await sheet(page);
  assert.deepEqual(again.png, snapshot.sheet.png, "a reopened project exports the same sheet");
  assert.deepEqual(again.json, snapshot.sheet.json, "and the same clips");
  assert.deepEqual((await project(page)).bytes, saved.bytes, "and saves the same project file");
  assert.deepEqual(unexpected, []);

  // A plain PNG opens as one layer, one clip, and one frame.
  assert.ok((await statusAfter(page, () => choose(page, "walker.png", again.png))).includes("Opened walker.png"));
  assert.deepEqual(await page.locator("#art").evaluate(canvas => [canvas.width, canvas.height]), [18, 4]);
  assert.equal(await page.locator("#layers li").count(), 1);
  assert.equal(await page.locator("#clips li").count(), 1);
  assert.equal(await page.locator("#frames li").count(), 1);
  assert.deepEqual(await canvasData(page, "#art"), again.image.data);
}

if (process.argv.length > 2) throw new Error("Usage: node scripts/smoke-pixel-art.mjs");

const server = await servePixelArt(0);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const page = await browser.newPage({ acceptDownloads: true });
    page.setDefaultTimeout(8_000);
    /** @type {string[]} */
    const unexpected = [];
    /** @type {{accept: boolean, resolve: (message: string) => void}[]} */
    const answers = [];
    page.on("dialog", dialog => {
      const answer = answers.shift();
      if (!answer) {
        unexpected.push(dialog.message());
        return dialog.dismiss();
      }
      answer.resolve(dialog.message());
      return answer.accept ? dialog.accept() : dialog.dismiss();
    });
    await page.goto(`http://127.0.0.1:${server.address().port}/`);
    await page.locator("#status", { hasText: "Ready." }).waitFor();
    assert.equal(await page.locator("#dirty").textContent(), "No project open");
    const timings = [await small(page, unexpected, answers), await authoring(page, unexpected, answers), await large(page)].filter(Boolean);
    assert.deepEqual(unexpected, []);
    console.log("Pixel Art Maker smoke passed: keyboard and pointer edits, layers, timeline, playback, onion skin, palette, project files, sheet export, and spritecheck");
    console.log(JSON.stringify({ benchmark: "goje-pixel-art", chromium_version: browser.version(), timings }));
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
