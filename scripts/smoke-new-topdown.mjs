/** @file Play the web build of a fresh `goje new -template topdown` game in Chromium: title, walk, wall, pause, a rebound key, and a save and a load that survive a reload. */

import assert from "node:assert/strict";
import { promisify } from "node:util";

import { chromium } from "playwright";
import { PNG } from "pngjs";

import { serveAssets } from "./playground-server.mjs";

/** @type {Map<string, [string, string]>} Files of a `goje build` web directory. */
const routes = new Map([
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/wasm_exec.js", ["wasm_exec.js", "text/javascript; charset=utf-8"]],
  ["/game.wasm", ["game.wasm", "application/wasm"]],
  ["/manifest.webmanifest", ["manifest.webmanifest", "application/manifest+json"]],
  ["/icon-512.png", ["icon-512.png", "image/png"]],
]);

/** The template's room is 20 × 12 cells of 16 pixels. */
const width = 320, height = 192;
const player = [232, 84, 72];
const wall = [99, 112, 129];

const directory = process.argv[2];
if (!directory || process.argv.length !== 3) throw new Error("Usage: node scripts/smoke-new-topdown.mjs WEB_DIRECTORY");

const server = await serveAssets(0, directory, routes);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    // The page is the room's size doubled, so the canvas is not letterboxed.
    const page = await browser.newPage({ viewport: { width: 2 * width, height: 2 * height } });
    page.setDefaultTimeout(5_000);
    await page.goto(`http://127.0.0.1:${server.address().port}/`, { timeout: 15_000 });
    await play(page);
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}

/**
 * @param {import("playwright").Page} page - The game's page.
 */
async function play(page) {
  const canvas = page.locator("#goje");

  /** @returns {Promise<PNG>} The canvas as the player sees it. */
  async function shot() {
    return PNG.sync.read(await canvas.screenshot({ timeout: 2_000 }));
  }
  /**
   * @param {PNG} png - A screenshot.
   * @param {number[]} rgb - A color.
   * @returns {{ x: number, y: number } | null} Upper-left corner of the pixels of that color, in logical pixels.
   */
  function find(png, rgb) {
    let left = Infinity, top = Infinity;
    for (let y = 0; y < png.height; y++) {
      for (let x = 0; x < png.width; x++) {
        const i = (y * png.width + x) * 4;
        if (rgb.every((channel, c) => png.data[i + c] === channel)) {
          left = Math.min(left, x * width / png.width);
          top = Math.min(top, y * height / png.height);
        }
      }
    }
    return left === Infinity ? null : { x: Math.floor(left), y: Math.floor(top) };
  }
  /**
   * Poll until the player is where the predicate wants it.
   * @param {string} description - Expected state for the failure message.
   * @param {(at: { x: number, y: number }) => boolean} expected - Position predicate.
   * @param {number} [timeout] - Milliseconds to keep polling.
   * @returns {Promise<{ x: number, y: number }>} The matching position.
   */
  async function playerAt(description, expected, timeout = 5_000) {
    const deadline = Date.now() + timeout;
    do {
      const at = find(await shot(), player);
      if (at && expected(at)) return at;
    } while (Date.now() < deadline);
    assert.fail(`the player was not ${description}`);
  }
  const tap = key => page.keyboard.press(key, { delay: 60 });
  /** Hold a key for a while, then let go. */
  async function hold(key, ms) {
    await page.keyboard.down(key);
    await page.waitForTimeout(ms);
    await page.keyboard.up(key);
  }

  await canvas.focus();
  // The title shows no player. Enter chooses Play, the first item.
  await page.waitForTimeout(500);
  assert.equal(find(await shot(), player), null, "the title drew the player");
  await tap("Enter");
  const start = await playerAt("drawn after Play", () => true, 10_000);

  // A key moves it right, and the wall of the middle room stops it.
  await hold("ArrowRight", 600);
  const moved = await playerAt("moved right by the keyboard", at => at.x > start.x + 10);
  await hold("ArrowRight", 2_000);
  const walled = await playerAt("stopped by the wall", at => at.x >= moved.x);
  assert.ok(walled.x + 10 <= 128, `the player walked into the wall at x=${walled.x}`);
  await hold("ArrowLeft", 2_500);
  const edge = await playerAt("stopped at the left wall", () => true);
  assert.ok(edge.x >= 16, `the player walked into the wall column at x=${edge.x}`);

  // Escape pauses: the room dims, and a held key does not move the player.
  await tap("Escape");
  await page.waitForTimeout(300);
  assert.ok(find(await shot(), player) === null, "the pause menu did not dim the player");
  assert.equal(find(await shot(), wall), null, "the pause menu did not dim the walls");
  await hold("ArrowRight", 600);
  await tap("Escape"); // Cancel: back to the game.
  const resumed = await playerAt("back after the pause", () => true);
  assert.deepEqual(resumed, edge, "the game moved while it was paused");

  // Rebind Up to I in the settings screen: Settings, Enter, the key, and back to the game.
  await tap("Escape");
  await tap("ArrowDown"); // Save / load.
  await tap("ArrowDown"); // Settings.
  await tap("Enter");
  await tap("Enter"); // The first item is Up.
  await page.waitForTimeout(300);
  await tap("KeyI");
  await page.waitForTimeout(200);
  await tap("Escape"); // Back to the pause menu.
  await tap("Escape"); // Resume.
  await hold("ArrowDown", 400);
  const low = await playerAt("moved down", at => at.y > resumed.y);
  await hold("KeyI", 400);
  const saved = await playerAt("moved up by the rebound key", at => at.y < low.y);

  // Save to the first slot from the pause menu: Save / load, slot 1, Save. Then walk away and
  // load it: the player is back where it was saved.
  await tap("Escape");
  await tap("ArrowDown");
  await tap("Enter");
  await tap("Enter"); // Slot 1.
  await tap("Enter"); // The first action of an empty slot is Save.
  await page.waitForTimeout(200);
  await tap("Escape"); // Back to the pause menu.
  await tap("Escape"); // Resume.
  await hold("ArrowDown", 400);
  await playerAt("moved away from the save", at => at.y > saved.y);
  await tap("Escape");
  await tap("ArrowDown");
  await tap("Enter");
  await tap("Enter"); // Slot 1 now offers save, load, delete.
  await tap("ArrowDown");
  await tap("Enter"); // Load.
  assert.deepEqual(await playerAt("back at the saved place", at => at.y === saved.y), saved, "Load did not restore the player");

  // A reload keeps the slot and the rebound key: Load game on the title, slot 1, Load.
  await page.reload();
  await canvas.focus();
  await page.waitForTimeout(500);
  await tap("ArrowDown");
  await tap("Enter");
  await tap("Enter");
  await tap("Enter"); // The title has no game to save, so the first action is Load.
  assert.deepEqual(await playerAt("restored after a reload", () => true, 10_000), saved, "the save did not survive a reload");
  await hold("KeyI", 300);
  await playerAt("moved up by the rebound key after a reload", at => at.y < saved.y);
  console.log("Goje new topdown smoke passed: title, walk, wall stop, pause, a rebound key, and a save and load across a reload");
}
