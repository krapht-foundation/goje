/** @file Play Hero's `goje build` web output in Chromium with real keyboard and touch input. */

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

const width = 480, height = 270;
const heart = [224, 72, 72, 255], emptyHeart = [52, 62, 80, 255];
const ready = [248, 190, 66, 255];
/** The touch buttons, as logical rectangles: [x, y, width, height]. */
const attackButton = [394, 178, 76, 76], dashButton = [322, 202, 60, 52];
/** The game ignores restart buttons this long after an ending, in milliseconds (30 ticks). */
const restartDelay = 600;

const directory = process.argv[2];
if (!directory || process.argv.length !== 3) throw new Error("Usage: node scripts/smoke-hero.mjs WEB_DIRECTORY");

const server = await serveAssets(0, directory, routes);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    // The page is 16:9 like the game, so the canvas is not letterboxed.
    const page = await browser.newPage({ viewport: { width: 800, height: 450 }, hasTouch: true });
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
 * @param {import("playwright").Page} page - The Hero page.
 */
async function play(page) {
  const canvas = page.locator("#goje");

  /**
   * @returns {Promise<{ is: (x: number, y: number, color: number[]) => boolean, bright: () => number,
   *   colors: (x: number, y: number, w: number, h: number) => number }>}
   *   The presented frame, sampled in logical pixels.
   */
  async function shoot() {
    const png = PNG.sync.read(await canvas.screenshot({ timeout: 2_000 }));
    const offset = (x, y) =>
      (Math.floor((y + 0.5) * png.height / height) * png.width + Math.floor((x + 0.5) * png.width / width)) * 4;
    return {
      is: (x, y, color) => color.every((channel, i) => png.data[offset(x, y) + i] === channel),
      // How many different colors the rectangle holds, in logical pixels.
      colors: (x, y, w, h) => {
        const seen = new Set();
        for (let py = Math.floor(y * png.height / height); py < Math.ceil((y + h) * png.height / height); py++) {
          for (let px = Math.floor(x * png.width / width); px < Math.ceil((x + w) * png.width / width); px++) {
            seen.add(png.data.readUInt32LE((py * png.width + px) * 4));
          }
        }
        return seen.size;
      },
      // Cream pixels below the HUD: the swing's slash, plus the tomato's eyes.
      bright: () => {
        let n = 0;
        for (let i = Math.floor(png.height * 0.25) * png.width * 4; i < png.data.length; i += 4) {
          if (png.data[i] >= 215 && png.data[i + 1] >= 210 && png.data[i + 2] >= 190) n++;
        }
        return n;
      },
    };
  }

  /**
   * Poll presented frames until one matches.
   * @param {string} description - Expected state for the failure message.
   * @param {(shot: Awaited<ReturnType<typeof shoot>>) => boolean} expected - Frame predicate.
   * @param {number} [timeout] - Milliseconds to keep polling.
   */
  async function frame(description, expected, timeout = 5_000) {
    const deadline = Date.now() + timeout;
    do if (expected(await shoot())) return; while (Date.now() < deadline);
    assert.fail(`Hero did not show ${description}`);
  }

  const bounds = async () => {
    const box = await canvas.boundingBox();
    assert.ok(box);
    return box;
  };
  /**
   * @param {number[]} button - Logical rectangle.
   */
  const tap = async button => {
    const box = await bounds();
    await page.touchscreen.tap(
      box.x + box.width * (button[0] + button[2] / 2) / width,
      box.y + box.height * (button[1] + button[3] / 2) / height);
  };
  const fresh = shot => shot.is(15, 15, heart) && shot.is(12, 28, ready);
  /**
   * Press a key or tap a button, and prove the swing's slash appears.
   * @param {string} how - Input name for the failure message.
   * @param {() => Promise<void>} act - Starts the swing.
   */
  async function swing(how, act) {
    await frame("a ready hero", fresh);
    await page.waitForTimeout(400); // A swing or dash in progress ignores new commands.
    const base = (await shoot()).bright();
    await act();
    // The slash is on screen for about 150 ms of the 300 ms swing.
    await frame(`a slash after a ${how} swing`, shot => shot.bright() > base + 60, 1_000);
  }
  /**
   * Press a key or tap a button, and prove the dash meter starts charging and refills.
   * @param {string} how - Input name for the failure message.
   * @param {() => Promise<void>} act - Starts the dash.
   */
  async function dash(how, act) {
    await frame("a ready hero", fresh);
    await page.waitForTimeout(400);
    await act();
    await frame(`the dash meter emptied after a ${how} dash`, shot => !shot.is(12, 28, ready), 1_000);
    await frame("the dash meter ready again", shot => shot.is(12, 28, ready), 3_000);
  }

  await frame("a fresh game with full health and a ready dash", fresh, 10_000);
  // The label at the top right sits on the plain background. Multisampling would blend the
  // edges of its glyphs with their neighbors in the font image and add more colors.
  await frame("a wave label of only text and background colors", shot => shot.colors(408, 6, 64, 16) === 2);
  await canvas.focus();
  await swing("Space", () => page.keyboard.press("Space"));
  await dash("Shift", () => page.keyboard.press("Shift"));
  await swing("touch", () => tap(attackButton));
  await dash("touch", () => tap(dashButton));

  // An idle hero loses; each ending restarts from its own confirm: a key, then a touch.
  const lose = async () => {
    await frame("every heart empty after the loss", shot => shot.is(15, 15, emptyHeart), 30_000);
    await page.waitForTimeout(restartDelay);
  };
  await lose();
  await page.keyboard.press("Enter");
  await frame("a fresh game after Enter", fresh);
  await lose();
  await tap(attackButton);
  await frame("a fresh game after a touch", fresh);
  console.log("Hero web smoke passed: first frame, clean text, Space and touch swings, Shift and touch dashes, " +
    "a loss, Enter restart, and touch restart");
}
