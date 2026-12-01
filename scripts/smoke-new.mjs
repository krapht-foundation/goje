/** @file Play the web build of a fresh `goje new` game in Chromium: it moves by key and by tap, and walls stop it. */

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

/** The template's room is 10 × 7 cells of 32 pixels. */
const width = 320, height = 224;
const eye = [244, 241, 235];

const directory = process.argv[2];
if (!directory || process.argv.length !== 3) throw new Error("Usage: node scripts/smoke-new.mjs WEB_DIRECTORY");

const server = await serveAssets(0, directory, routes);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    // The page is the room's size doubled, so the canvas is not letterboxed.
    const page = await browser.newPage({ viewport: { width: 2 * width, height: 2 * height }, hasTouch: true });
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
  /** @returns {Promise<{ x: number, y: number } | null>} Upper-left corner of the tomato's eye whites, in logical pixels. */
  async function eyes() {
    const png = PNG.sync.read(await canvas.screenshot({ timeout: 2_000 }));
    let left = Infinity, top = Infinity;
    for (let y = 0; y < png.height; y++) {
      for (let x = 0; x < png.width; x++) {
        const i = (y * png.width + x) * 4;
        if (eye.every((channel, c) => png.data[i + c] === channel)) {
          left = Math.min(left, x * width / png.width);
          top = Math.min(top, y * height / png.height);
        }
      }
    }
    return left === Infinity ? null : { x: Math.floor(left), y: Math.floor(top) };
  }
  /**
   * Poll until the tomato is where the predicate wants it.
   * @param {string} description - Expected state for the failure message.
   * @param {(at: { x: number, y: number }) => boolean} expected - Position predicate.
   * @param {number} [timeout] - Milliseconds to keep polling.
   * @returns {Promise<{ x: number, y: number }>} The matching position.
   */
  async function tomato(description, expected, timeout = 5_000) {
    const deadline = Date.now() + timeout;
    do {
      const at = await eyes();
      if (at && expected(at)) return at;
    } while (Date.now() < deadline);
    assert.fail(`the tomato was not ${description}`);
  }

  const start = await tomato("drawn", () => true, 10_000);
  await canvas.focus();

  // A key moves it right, one pixel a tick, and stops when released.
  await page.keyboard.down("ArrowRight");
  await tomato("moved right by the keyboard", at => at.x > start.x + 10);
  await page.keyboard.up("ArrowRight");

  // The left wall stops it: holding left long enough to cross the room leaves it inside.
  await page.keyboard.down("ArrowLeft");
  await page.waitForTimeout(2_500);
  const walled = await eyes();
  await page.waitForTimeout(300);
  const still = await eyes();
  await page.keyboard.up("ArrowLeft");
  assert.ok(walled && still && walled.x === still.x, "the tomato kept moving into the wall");
  assert.ok(still.x >= 32 - 8, `the tomato walked into the wall column at x=${still.x}`);
  assert.ok(still.x < start.x + 10, "the tomato never moved left");

  // A tap walks it toward the point, and it stops there.
  const box = await canvas.boundingBox();
  assert.ok(box);
  const goal = { x: 272, y: 176 };
  await page.touchscreen.tap(box.x + box.width * goal.x / width, box.y + box.height * goal.y / height);
  const arrived = await tomato("walked to a tapped point", at => Math.abs(at.x + 7 - goal.x) <= 2, 10_000);
  assert.ok(arrived.y > still.y, "the tap did not walk the tomato down the room");
  console.log("Goje new smoke passed: drawn tomato, keyboard move, wall stop, and walk to a tap");
}
