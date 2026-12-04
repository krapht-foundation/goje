/** @file Play the web build of the tutorial's last step in Chromium: the title, a start, and a token that raises the score. */

import assert from "node:assert/strict";
import { createHash } from "node:crypto";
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

/** The room is 14 × 9 cells of 32 pixels, and the score bar is its top row. */
const width = 448, height = 288, bar = 32;
/** Colors that only one thing in the game uses. */
const titleText = [180, 160, 255];
const scoreText = [250, 204, 21];
const token = [80, 200, 220];

const directory = process.argv[2];
if (!directory || process.argv.length !== 3) throw new Error("Usage: node scripts/smoke-tutorial.mjs WEB_DIRECTORY");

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
  /**
   * Look at the canvas: how many pixels have each color, and what the score bar looks like.
   * @returns {Promise<{ title: number, token: number, bar: string, score: number }>} The counts, and a digest of the bar's text pixels.
   */
  async function look() {
    const png = PNG.sync.read(await canvas.screenshot({ timeout: 2_000 }));
    const barRows = Math.ceil(bar * png.height / height);
    const counts = { title: 0, token: 0, score: 0 };
    const mask = Buffer.alloc(png.width * barRows);
    for (let y = 0; y < png.height; y++) {
      for (let x = 0; x < png.width; x++) {
        const i = (y * png.width + x) * 4;
        const is = color => color.every((channel, c) => png.data[i + c] === channel);
        if (is(titleText)) counts.title++;
        if (is(token)) counts.token++;
        if (y < barRows && is(scoreText)) {
          counts.score++;
          mask[y * png.width + x] = 1;
        }
      }
    }
    return { ...counts, bar: createHash("sha256").update(mask).digest("hex") };
  }
  /**
   * Poll until the canvas looks as the predicate wants.
   * @param {string} description - Expected state for the failure message.
   * @param {(seen: Awaited<ReturnType<typeof look>>) => boolean} expected - Predicate over what the canvas shows.
   * @param {number} [timeout] - Milliseconds to keep polling.
   * @returns {Promise<Awaited<ReturnType<typeof look>>>} The matching look.
   */
  async function until(description, expected, timeout = 8_000) {
    const deadline = Date.now() + timeout;
    do {
      const seen = await look();
      if (expected(seen)) return seen;
    } while (Date.now() < deadline);
    assert.fail(`the canvas did not show ${description}`);
  }

  await until("the title", seen => seen.title > 0 && seen.token === 0, 10_000);
  await canvas.focus();
  await page.keyboard.press("Enter");
  const level = await until("the level with its tokens and score bar", seen => seen.title === 0 && seen.token > 0 && seen.score > 0);

  // Walk right along the top row to the first token, and the score changes when it is taken.
  await page.keyboard.down("ArrowRight");
  try {
    const scored = await until("a new score", seen => seen.bar !== level.bar);
    assert.ok(scored.token < level.token, "a token was still drawn after the score changed");
  } finally {
    await page.keyboard.up("ArrowRight");
  }
  console.log("Tutorial web smoke passed: title, start, a token taken, and the score changed");
}
