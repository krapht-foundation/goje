/** @file Verify event and hitbox editing in the Sprite Clip Editor, down to the validated download. */

import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

import { chromium } from "playwright";

import { serveSpriteEditor } from "./sprite-editor-server.mjs";

const pngPath = fileURLToPath(new URL("../sprite/testdata/tomato.png", import.meta.url));
const jsonPath = fileURLToPath(new URL("../sprite/testdata/tomato.json", import.meta.url));
const root = fileURLToPath(new URL("..", import.meta.url));
// The first idle frame is 24 × 20 at the sheet origin, with its pivot at 12, 20.
const ORIGIN = [12, 20];

/**
 * Drive the editor on one page.
 * @param {import("playwright").Page} page - Chromium page with downloads accepted.
 * @param {string} url - Loopback address of the editor.
 * @returns {Promise<{ events: string[], hitboxes: string[], data: Buffer }>} Final lists and the exported sidecar.
 */
async function author(page, url) {
  await page.goto(url);
  const status = page.locator("#status");
  const dirty = page.locator("#dirty");
  const sheet = page.locator("#sheet");
  const events = () => page.locator("#event option").allTextContents();
  const boxes = () => page.locator("#hitbox option").allTextContents();
  const press = (id, key = "Enter") => page.locator(`#${id}`).press(key);
  /** @returns {Promise<Buffer>} The sidecar the Download JSON button hands to the browser. */
  const download = async () => {
    const pending = page.waitForEvent("download");
    await page.locator("#export").click();
    return readFile(await (await pending).path());
  };
  /**
   * @param {string} file - Name of the sidecar to open with the tomato sheet.
   * @param {Buffer} buffer - Its bytes.
   */
  const open = async (file, buffer) => {
    await page.locator("#png-file").setInputFiles(pngPath);
    await page.locator("#json-file").setInputFiles(file ? { name: file, mimeType: "application/json", buffer } : []);
    await page.locator("#open").click();
    await status.filter({ hasText: "Opened tomato.png" }).waitFor();
  };
  await status.filter({ hasText: "Ready." }).waitFor();

  // A file with no events or hitboxes stays version 1, even after edits that leave none.
  const original = await readFile(jsonPath);
  await open("tomato.json", original);
  const plain = await download();
  assert.equal(JSON.parse(plain.toString("utf8")).version, 1);
  assert.ok(!/events|hitboxes/.test(plain.toString("utf8")));
  await page.locator("#event-name").fill("step");
  await press("add-event");
  await press("add-hitbox");
  assert.equal(await dirty.textContent(), "Unsaved changes");
  await press("remove-event");
  await press("remove-hitbox");
  const again = await download();
  assert.ok(plain.equals(again), "removing every event and hitbox restores the version 1 bytes");
  await open("tomato.json", original);
  assert.deepEqual([await events(), await boxes()], [[], []]);

  // Events, by keyboard.
  await page.locator("#event-name").fill("Bad-name");
  await press("add-event");
  assert.match(await status.textContent(), /invalid event name "Bad-name": use .*lowercase/);
  assert.equal(await status.getAttribute("data-error"), "");
  assert.deepEqual(await events(), []);
  await page.locator("#event-name").fill("step");
  await press("add-event");
  await page.locator("#event-name").fill("dust");
  await press("add-event");
  assert.deepEqual(await events(), ["1: step", "2: dust"]);
  await page.locator("#event").selectOption("1");
  assert.equal(await page.locator("#event-name").inputValue(), "dust");
  await page.locator("#event-name").fill("puff");
  await press("rename-event");
  await press("event-up");
  assert.deepEqual(await events(), ["1: puff", "2: step"]);
  await press("event-down");
  assert.deepEqual(await events(), ["1: step", "2: puff"]);
  await press("remove-event");
  assert.deepEqual(await events(), ["1: step"]);
  await page.locator("#undo").click();
  assert.deepEqual(await events(), ["1: step", "2: puff"]);
  for (let i = 0; i < 3; i++) await page.locator("#undo").click();
  assert.deepEqual(await events(), ["1: step", "2: dust"]);
  for (let i = 0; i < 4; i++) await page.locator("#redo").click();
  assert.deepEqual(await events(), ["1: step"]);
  await page.locator("#event-name").fill("a");
  for (let i = 0; i < 7; i++) await press("add-event");
  await press("add-event");
  assert.match(await status.textContent(), /at most 8 events/);
  for (let i = 0; i < 7; i++) await press("remove-event");
  assert.deepEqual(await events(), ["1: step"]);

  // Hitboxes, by fields and arrow keys. A new one is the frame's rectangle, relative to the pivot.
  await press("add-hitbox");
  assert.deepEqual(await boxes(), ["1: hit, x -12, y -20, 24×20"]);
  for (const [id, value] of [["x", "2"], ["y", "-10"], ["width", "8"], ["height", "6"]]) await page.locator(`#hitbox-${id}`).fill(value);
  await press("apply-hitbox");
  assert.deepEqual(await boxes(), ["1: hit, x 2, y -10, 8×6"]);
  await page.locator("#hitbox-width").fill("0");
  await press("apply-hitbox");
  assert.match(await status.textContent(), /width and height of 1–4096/);
  assert.deepEqual(await boxes(), ["1: hit, x 2, y -10, 8×6"]);
  await sheet.focus();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Shift+ArrowDown");
  assert.deepEqual(await boxes(), ["1: hit, x 3, y -11, 8×7"]);
  assert.match(await status.textContent(), /Resized hitbox hit/);
  await page.keyboard.press("Shift+ArrowLeft");
  await page.keyboard.press("Shift+ArrowRight");
  await page.locator("#undo").click();
  await page.locator("#redo").click();
  assert.deepEqual(await boxes(), ["1: hit, x 3, y -11, 8×7"]);
  // The overlay draws the selected hitbox's left edge in the selected color.
  const zoom = Number(await page.locator("#zoom").inputValue());
  const edge = await sheet.evaluate((canvas, [x, y]) => [...canvas.getContext("2d").getImageData(x, y, 1, 1).data], [(ORIGIN[0] + 3) * zoom, (ORIGIN[1] - 11) * zoom + 8]);
  assert.deepEqual(edge, [255, 159, 26, 255]);

  // Hitboxes, by pointer. Each drag is one edit, and Escape cancels one.
  await page.locator("#tool-hitbox").check();
  await page.locator("#hitbox-name").fill("ptr");
  await sheet.scrollIntoViewIfNeeded();
  const area = await sheet.boundingBox();
  const at = (/** @type {number} */ x, /** @type {number} */ y) => [area.x + x * area.width / 98, area.y + y * area.height / 24];
  /** Drag between two sheet positions in pixels, with optional cancel. */
  const drag = async (from, to, cancel = false) => {
    await page.mouse.move(...at(...from));
    await page.mouse.down();
    await page.mouse.move(...at(...to), { steps: 4 });
    if (cancel) await page.keyboard.press("Escape");
    await page.mouse.up();
  };
  await drag([0.5, 0.5], [5.5, 3.5]);
  assert.deepEqual(await boxes(), ["1: hit, x 3, y -11, 8×7", "2: ptr, x -12, y -20, 6×4"]);
  await drag([2.5, 1.5], [5.5, 3.5]);
  assert.deepEqual((await boxes())[1], "2: ptr, x -9, y -18, 6×4");
  await drag([9, 6], [11, 9]); // The bottom-right corner, to the grid point two right and three down.
  assert.deepEqual((await boxes())[1], "2: ptr, x -9, y -18, 8×7");
  await drag([5.5, 4.5], [8.5, 6.5], true);
  assert.deepEqual((await boxes())[1], "2: ptr, x -9, y -18, 8×7");
  assert.match(await status.textContent(), /canceled/);
  for (const want of ["2: ptr, x -9, y -18, 6×4", "2: ptr, x -12, y -20, 6×4"]) {
    await page.locator("#undo").click();
    assert.equal((await boxes())[1], want, "one undo reverts one drag");
  }
  await page.locator("#undo").click();
  assert.equal((await boxes()).length, 1);
  for (let i = 0; i < 3; i++) await page.locator("#redo").click();
  assert.deepEqual((await boxes())[1], "2: ptr, x -9, y -18, 8×7");
  await page.locator("#tool-frame").check();

  // A duplicate keeps the data, and a hitbox select and removal work from the lists.
  await press("duplicate-frame");
  assert.deepEqual([await events(), (await boxes()).length], [["1: step"], 2]);
  await page.locator("#undo").click();
  await page.locator("#frame").selectOption("0");
  await page.locator("#hitbox").selectOption("0");
  assert.equal(await page.locator("#hitbox-width").inputValue(), "8");
  await press("remove-hitbox");
  assert.deepEqual(await boxes(), ["1: ptr, x -9, y -18, 8×7"]);
  await page.locator("#undo").click();

  // The download is version 2, passes spritecheck, and reopens with the same lists.
  const data = await download();
  assert.equal(await dirty.textContent(), "Saved");
  const sidecar = JSON.parse(data.toString("utf8"));
  assert.equal(sidecar.version, 2);
  assert.deepEqual(sidecar.clips[0].frames[0].events, ["step"]);
  assert.deepEqual(sidecar.clips[0].frames[0].hitboxes, [
    { name: "hit", x: 3, y: -11, width: 8, height: 7 },
    { name: "ptr", x: -9, y: -18, width: 8, height: 7 },
  ]);
  const dir = await mkdtemp(join(tmpdir(), "sprite-clip-events-"));
  try {
    const file = join(dir, "tomato.json");
    await writeFile(file, data);
    await promisify(execFile)(process.env.GO ?? "go", ["run", "./cmd/spritecheck", pngPath, file], { cwd: root });
  } finally {
    await rm(dir, { recursive: true });
  }
  const result = { events: await events(), hitboxes: await boxes(), data };
  await open("download.json", data);
  assert.deepEqual([await events(), await boxes()], [result.events, result.hitboxes]);
  return result;
}

const server = await serveSpriteEditor(0);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const page = await browser.newPage({ acceptDownloads: true });
    page.setDefaultTimeout(8_000);
    await author(page, `http://127.0.0.1:${server.address().port}/`);
    console.log("Sprite clip event smoke passed: keyboard and pointer events and hitboxes, history, version 1 bytes, spritecheck, and reopen");
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
