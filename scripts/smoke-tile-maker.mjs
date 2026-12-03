/** @file Verify the Tile Maker's visible editing and PNG download in Chromium. */

import assert from "node:assert/strict";
import { readFile, writeFile } from "node:fs/promises";
import { promisify } from "node:util";

import { chromium } from "playwright";
import { PNG } from "pngjs";

import { serveTileMaker } from "./tile-maker-server.mjs";

const width = 32;
const height = 16;
const blue = [56, 107, 176, 255];
const accent = [222, 122, 66, 255];
const clear = [0, 0, 0, 0];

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
 * Select a PNG with the Open button's file chooser.
 * @param {import("playwright").Page} page - Running editor.
 * @param {string | {name: string, mimeType: string, buffer: Buffer}} source - File path or in-memory fixture.
 * @param {string} [name] - Accessible name of the open button.
 * @returns {Promise<void>} Resolves when the chooser accepts the file.
 */
async function openPNG(page, source, name = "Open PNG") {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name }).click();
  await (await chooser).setFiles(source);
}

/**
 * Answer a replacement prompt and check the action the prompt describes.
 * @param {import("playwright").Page} page - Running editor.
 * @param {RegExp} expected - Expected prompt text.
 * @param {boolean} accept - Whether to confirm discarding edits.
 * @returns {Promise<void>} Resolves when the dialog has been answered.
 */
async function replacement(page, expected, accept) {
  const dialog = await page.waitForEvent("dialog");
  const text = dialog.message();
  if (accept) await dialog.accept();
  else await dialog.dismiss();
  assert.match(text, expected);
}

/**
 * Interact with the editor and verify the PNG read from the browser's download.
 * @param {import("playwright").Page} page - Isolated test page with downloads enabled.
 * @param {string} url - Loopback Tile Maker address.
 * @param {string | undefined} output - Optional destination for the exact download bytes.
 * @returns {Promise<{stroke_ms: number, export_ms: number}>} Browser workflow timings.
 */
async function author(page, url, output) {
  await page.goto(url);
  await page.getByText("Ready. Draw a tile or open a PNG.", { exact: true }).waitFor();
  const button = /** @param {string} name - Accessible button name. */ name => page.getByRole("button", { name, exact: true });
  const grid = page.getByRole("group", { name: "Tile editing grid" });
  const erased = button("Eraser");
  const pencil = button("Pencil");
  const undo = button("Undo");
  const redo = button("Redo");
  const status = page.locator("#status");
  const dirty = page.locator("#dirty");
  await button("New tile").click();
  assert.equal(await dirty.textContent(), "Saved");
  assert.deepEqual(await pixel(page, "#tile", 1, 3), clear);

  await grid.focus();
  // Keep the keyboard mark away from the playground's transparent-corner probes.
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  assert.deepEqual(await pixel(page, "#tile", 1, 3), blue);
  assert.equal(await page.locator("#coordinate").textContent(), "(1, 3)");

  const box = await grid.boundingBox();
  assert.ok(box);
  /**
   * Move to a cell center or to a coordinate outside the board.
   * @param {number} x - Pixel column.
   * @param {number} y - Pixel row.
   */
  const move = (x, y) => page.mouse.move(box.x + box.width * (x + 0.5) / width, box.y + box.height * (y + 0.5) / height);
  await page.getByLabel("Color", { exact: true }).fill("#de7a42");
  await move(6, 4);
  const strokeStart = performance.now();
  await page.mouse.down();
  // Put an off-center highlight inside the diamond for the playground's pixel probes.
  await move(15, 4);
  await move(15, 3);
  await move(11, 3);
  await move(11, 5);
  await move(15, 5);
  await move(15, 6);
  await move(11, 6);
  await move(11, -1);
  await move(20, -1);
  await move(20, 4);
  await page.mouse.up();
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  const stroke_ms = performance.now() - strokeStart;
  assert.deepEqual(await pixel(page, "#tile", 10, 4), accent, "stroke interpolates inside the grid");
  assert.deepEqual(await pixel(page, "#tile", 17, 4), clear, "stroke does not cross the outside gap");
  assert.deepEqual(await pixel(page, "#tile", 20, 4), accent);
  assert.deepEqual(await pixel(page, "#native", 1, 3), blue);
  for (const [x, y] of [[17, 3], [33, 11], [1, 11], [17, 19]]) {
    assert.deepEqual(await pixel(page, "#repeat", x, y), blue, "repeat uses courtyard offsets");
  }

  await erased.click();
  await grid.focus();
  await page.keyboard.press("Space");
  assert.deepEqual(await pixel(page, "#tile", 20, 4), clear);
  await undo.click();
  assert.deepEqual(await pixel(page, "#tile", 20, 4), accent);
  await redo.click();
  assert.deepEqual(await pixel(page, "#tile", 20, 4), clear);
  await pencil.click();
  await move(25, 7);
  await page.mouse.down();
  await page.keyboard.press("Tab"); // Leaving grid focus interrupts the live stroke.
  await page.mouse.up();
  assert.deepEqual(await pixel(page, "#tile", 25, 7), clear);
  await page.getByLabel("Diamond guide").uncheck();
  assert.equal(await page.locator("#guide").isVisible(), false);
  await page.getByLabel("Diamond guide").check();
  assert.equal(await page.locator("#guide").isVisible(), true);

  const newPrompt = replacement(page, /create a blank tile/, false);
  await Promise.all([newPrompt, button("New tile").click()]);
  const imported = new PNG({ width, height });
  imported.data.set([255, 0, 0, 127], (11 * width + 2) * 4);
  const fixture = { name: "source.png", mimeType: "image/png", buffer: PNG.sync.write(imported) };
  await Promise.all([replacement(page, /open this PNG/, false), openPNG(page, fixture)]);
  await openPNG(page, { ...fixture, buffer: Buffer.from("not a PNG") });
  await page.locator("#status[data-error]").waitFor();
  assert.match(await status.textContent(), /PNG/);
  await openPNG(page, { ...fixture, buffer: Buffer.alloc(64 * 1024 + 1) });
  await page.getByText("PNG exceeds 65536 bytes.", { exact: true }).waitFor();
  assert.deepEqual(await pixel(page, "#tile", 1, 3), blue);
  assert.equal(await dirty.textContent(), "Unsaved changes");
  // Undo still restores the erased pixel after canceled and invalid replacements.
  await undo.click();
  assert.deepEqual(await pixel(page, "#tile", 20, 4), accent);
  await redo.click();

  const exportStart = performance.now();
  const [download] = await Promise.all([page.waitForEvent("download"), button("Export PNG").click()]);
  const export_ms = performance.now() - exportStart;
  const path = await download.path();
  assert.equal(download.suggestedFilename(), "tile.png");
  const bytes = await readFile(path);
  const result = PNG.sync.read(bytes);
  const expected = new PNG({ width, height });
  expected.data.set(blue, (3 * width + 1) * 4);
  for (let y = 3; y <= 6; y++) {
    for (let x = y === 4 ? 6 : 11; x <= 15; x++) expected.data.set(accent, (y * width + x) * 4);
  }
  assert.equal(result.width, width);
  assert.equal(result.height, height);
  assert.deepEqual(result.data, expected.data, "export contains only authored pixels, with no overlays");
  assert.equal(await dirty.textContent(), "Saved");

  await openPNG(page, { name: download.suggestedFilename(), mimeType: "image/png", buffer: bytes });
  await page.getByText("Opened tile.png.", { exact: true }).waitFor();
  assert.deepEqual(await pixel(page, "#tile", 10, 4), accent);
  assert.equal(await undo.isDisabled(), true);
  await grid.focus();
  await page.keyboard.press("Enter");
  assert.equal(await dirty.textContent(), "Unsaved changes");
  await undo.click();
  assert.equal(await dirty.textContent(), "Saved");
  await openPNG(page, fixture);
  await page.getByText("Opened source.png.", { exact: true }).waitFor();
  assert.deepEqual(await pixel(page, "#tile", 2, 11), [255, 0, 0, 127]);
  await grid.focus();
  await page.keyboard.press("Enter");
  await Promise.all([replacement(page, /create a blank tile/, true), button("New tile").click()]);
  assert.equal(await dirty.textContent(), "Saved");
  assert.deepEqual(await pixel(page, "#tile", 2, 11), clear);
  if (output) await writeFile(output, bytes, { flag: "wx" });
  return { stroke_ms: Math.round(stroke_ms), export_ms: Math.round(export_ms) };
}

const cells = 8;
const green = [0, 200, 0, 255];
const red = [255, 0, 0, 255];

/**
 * Draw the pixels after `from` through `to` with the shared Bresenham walk, as the Go line does.
 * @param {[number, number]} from - Start pixel, already painted.
 * @param {[number, number]} to - End pixel.
 * @param {(x: number, y: number) => void} paint - Called for each pixel after the start.
 */
function line([x, y], [toX, toY], paint) {
  const dx = Math.abs(toX - x);
  const dy = Math.abs(toY - y);
  const sx = toX > x ? 1 : -1;
  const sy = toY > y ? 1 : -1;
  let balance = dx - dy;
  while (x !== toX || y !== toY) {
    const twice = 2 * balance;
    if (twice > -dy) { balance -= dy; x += sx; }
    if (twice < dx) { balance += dx; y += sy; }
    paint(x, y);
  }
}

/** @returns {Uint8Array} A 32 × 16 tile whose diamond is opaque green and whose corners are transparent. */
function diamond() {
  const data = new Uint8Array(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if (Math.abs(2 * x + 1 - width) + 2 * Math.abs(2 * y + 1 - height) <= width) data.set(green, (y * width + x) * 4);
    }
  }
  return data;
}

/**
 * Compute the 16 tiles that edge generation must produce from the interior tile.
 * @param {Uint8Array} interior - Tile 15.
 * @param {number[]} edge - Edge RGBA.
 * @returns {Uint8Array[]} Tiles 0 to 15.
 */
function expectedTiles(interior, edge) {
  // North is the upper right side, east the lower right, south the lower left, and west the upper left.
  const sides = [[[16, 0], [31, 8]], [[31, 8], [16, 15]], [[16, 15], [0, 8]], [[0, 8], [16, 0]]];
  return Array.from({ length: 16 }, (_, mask) => {
    const tileData = interior.slice();
    for (const [side, [from, to]] of sides.entries()) {
      if (mask & (1 << side)) continue;
      const paint = (/** @type {number} */ x, /** @type {number} */ y) => {
        if (interior[(y * width + x) * 4 + 3]) tileData.set(edge, (y * width + x) * 4);
      };
      paint(...from);
      line(from, to, paint);
    }
    return tileData;
  });
}

/**
 * Compose the 8 × 8 map as the page must draw it, back to front.
 * @param {Uint8Array[]} tiles - Tiles 0 to 15.
 * @param {Set<string>} ground - Ground cells as "x,y".
 * @returns {Uint8Array} 256 × 128 RGBA.
 */
function expectedMap(tiles, ground) {
  const mapWidth = cells * width;
  const data = new Uint8Array(4 * mapWidth * cells * height);
  const has = (/** @type {number} */ x, /** @type {number} */ y) => ground.has(`${x},${y}`);
  for (let y = 0; y < cells; y++) {
    for (let x = 0; x < cells; x++) {
      if (!has(x, y)) continue;
      const mask = (has(x, y - 1) ? 1 : 0) | (has(x + 1, y) ? 2 : 0) | (has(x, y + 1) ? 4 : 0) | (has(x - 1, y) ? 8 : 0);
      const originX = 16 * (x - y + cells - 1);
      const originY = 8 * (x + y);
      for (let row = 0; row < height; row++) {
        for (let column = 0; column < width; column++) {
          const source = (row * width + column) * 4;
          if (tiles[mask][source + 3]) data.set(tiles[mask].subarray(source, source + 4), ((originY + row) * mapWidth + originX + column) * 4);
        }
      }
    }
  }
  return data;
}

/**
 * Exercise set mode: generate edges, paint a variant, toggle preview cells, and download the set.
 * @param {import("playwright").Page} page - Fresh page with downloads enabled.
 * @param {string} url - Loopback Tile Maker address.
 * @param {string | undefined} setOutput - Optional destination for the exact set download bytes.
 * @returns {Promise<void>} Resolves after the preview and the download match the expected pixels.
 */
async function authorSet(page, url, setOutput) {
  await page.goto(url);
  await page.getByText("Ready. Draw a tile or open a PNG.", { exact: true }).waitFor();
  const button = /** @param {string} name - Accessible button name. */ name => page.getByRole("button", { name, exact: true });
  const grid = page.getByRole("group", { name: "Tile editing grid" });
  const map = page.getByRole("group", { name: "Preview map" });
  const dirty = page.locator("#dirty");
  await button("Tile set").click();
  assert.equal(await page.locator("#variants button").count(), 16);
  assert.equal(await page.locator("#export").isVisible(), false);
  await button("Variant 15, ground to north, east, south, west").waitFor();
  assert.equal(await button("Variant 0, ground to no neighbors").getAttribute("aria-pressed"), "true");

  // A plain tile opens as 16 copies, and edges then come from tile 15.
  const interior = diamond();
  const source = new PNG({ width, height });
  source.data.set(interior);
  await openPNG(page, { name: "plain.png", mimeType: "image/png", buffer: PNG.sync.write(source) }, "Open set PNG");
  await page.getByText("Opened plain.png.", { exact: true }).waitFor();
  assert.deepEqual(await pixel(page, "#tile", 16, 8), green);
  await page.getByLabel("Edge color").fill("#ff0000");
  await button("Generate edges").click();
  const tiles = expectedTiles(interior, red);

  // Paint one pixel on variant 5 with the keyboard.
  await button("Variant 5, ground to north, south").click();
  await grid.focus();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  assert.deepEqual(await pixel(page, "#tile", 1, 3), blue);
  tiles[5].set(blue, (3 * width + 1) * 4);
  // Mark variant 14 inside its diamond, away from the edge lines, with a pointer click.
  await button("Variant 14, ground to east, south, west").click();
  const box14 = await grid.boundingBox();
  assert.ok(box14);
  await page.mouse.click(box14.x + box14.width * 16.5 / width, box14.y + box14.height * 4.5 / height);
  assert.deepEqual(await pixel(page, "#tile", 16, 4), blue);
  tiles[14].set(blue, (4 * width + 16) * 4);
  await button("Variant 0, ground to no neighbors").click();
  assert.deepEqual(await pixel(page, "#tile", 1, 3), clear);
  assert.equal(await dirty.textContent(), "Unsaved changes");

  // Toggle cells by keyboard and by pointer, then compare the whole preview.
  const ground = new Set(["0,0"]);
  await map.focus();
  await page.keyboard.press("Enter");
  const box = await page.locator("#map-canvas").boundingBox();
  assert.ok(box);
  for (const [x, y] of [[1, 1], [2, 1], [1, 2], [2, 2], [4, 4], [3, 3]]) {
    await page.mouse.click(box.x + box.width * 16 * (x - y + cells) / (cells * width), box.y + box.height * 8 * (x + y + 1) / (cells * height));
    ground.add(`${x},${y}`);
  }
  await page.mouse.click(box.x + box.width * 16 * (3 - 3 + cells) / (cells * width), box.y + box.height * 8 * (3 + 3 + 1) / (cells * height));
  ground.delete("3,3");
  assert.equal(await page.locator("#map-cell").textContent(), "Cell (3, 3): not ground");
  const preview = await page.locator("#map-canvas").evaluate(canvas =>
    Array.from(canvas.getContext("2d").getImageData(0, 0, canvas.width, canvas.height).data));
  assert.deepEqual(preview, Array.from(expectedMap(tiles, ground)), "preview draws each ground cell with the tile for its mask");

  const [download] = await Promise.all([page.waitForEvent("download"), button("Download set").click()]);
  assert.equal(download.suggestedFilename(), "tileset.png");
  const bytes = await readFile(await download.path());
  const sheet = PNG.sync.read(bytes);
  assert.equal(sheet.width, 4 * width);
  assert.equal(sheet.height, 4 * height);
  const expected = new PNG({ width: 4 * width, height: 4 * height });
  for (const [mask, data] of tiles.entries()) {
    for (let row = 0; row < height; row++) {
      expected.data.set(data.subarray(row * width * 4, (row + 1) * width * 4), (((height * Math.floor(mask / 4) + row) * 4 + mask % 4) * width) * 4);
    }
  }
  assert.deepEqual(sheet.data, expected.data, "download is the 128 × 64 set");
  assert.equal(await dirty.textContent(), "Saved");
  if (setOutput) await writeFile(setOutput, bytes, { flag: "wx" });

  // Reopening the download restores the same tiles, and a wrong size is refused with text.
  await openPNG(page, { name: "tileset.png", mimeType: "image/png", buffer: bytes }, "Open set PNG");
  await page.getByText("Opened tileset.png.", { exact: true }).waitFor();
  await button("Variant 5, ground to north, south").click();
  assert.deepEqual(await pixel(page, "#tile", 1, 3), blue);
  await openPNG(page, { name: "wrong.png", mimeType: "image/png", buffer: PNG.sync.write(new PNG({ width: 64, height: 32 })) }, "Open set PNG");
  await page.locator("#status[data-error]").waitFor();
  assert.match(await page.locator("#status").textContent(), /128 × 64/);

  // Single tile mode is still there and untouched by the set.
  await button("Single tile").click();
  assert.equal(await page.locator("#export").isVisible(), true);
  assert.deepEqual(await pixel(page, "#tile", 1, 3), clear);
}

const output = process.argv[2];
const setOutput = process.argv[3];
if (process.argv.length > 4) throw new Error("Usage: node scripts/smoke-tile-maker.mjs [EXPORT_PATH [SET_EXPORT_PATH]]");

const server = await serveTileMaker(0);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const page = await browser.newPage({ acceptDownloads: true });
    page.setDefaultTimeout(8_000);
    const timings = await author(page, `http://127.0.0.1:${server.address().port}/`, output);
    console.log("Tile Maker smoke passed: keyboard and pointer edits, previews, history, replacement safety, download, and reopen");
    console.log(JSON.stringify({ benchmark: "goje-tile-maker", tile: "32x16", chromium_version: browser.version(), ...timings }));
    const setPage = await browser.newPage({ acceptDownloads: true });
    setPage.setDefaultTimeout(8_000);
    await authorSet(setPage, `http://127.0.0.1:${server.address().port}/`, setOutput);
    console.log("Tile Maker set smoke passed: edges, variant painting, preview map, set download, and reopen");
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
