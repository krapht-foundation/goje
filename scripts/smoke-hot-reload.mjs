/** @file Edit Hero's assets under `goje dev -target web` and check that the page follows without reloading. */

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { readFile, rename, writeFile } from "node:fs/promises";
import { createServer } from "node:net";

import { chromium } from "playwright";
import { PNG } from "pngjs";

const width = 480, height = 270;
const shipped = [215, 84, 73], blue = [60, 120, 230], green = [120, 210, 90];
const heart = [224, 72, 72, 255], ready = [248, 190, 66, 255];
/** The three colors of a wall block: its top and its two faces. */
const wallColors = [[126, 140, 158], [84, 98, 118], [58, 70, 88]];
const titleBackground = [10, 16, 26, 255];

const [goje, assets] = process.argv.slice(2);
if (!goje || !assets || process.argv.length !== 4) {
  throw new Error("Usage: node scripts/smoke-hot-reload.mjs GOJE_BINARY SCRATCH_ASSETS_DIRECTORY");
}

/** @returns {Promise<number>} A free loopback port. */
function freePort() {
  return new Promise((resolve, reject) => {
    const server = createServer().listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    }).on("error", reject);
  });
}

/** hero.png as shipped, which every repaint starts from because a cut file cannot be read back. */
let pristine;

/**
 * Repaint the tomato's body in hero.png, atomically or cut short like a broken save.
 * @param {number[]} to - The new body color.
 * @param {boolean} [cut] - Whether to write only the first half of the file.
 */
async function repaint(to, cut = false) {
  pristine ??= await readFile(`${assets}/hero.png`);
  const png = PNG.sync.read(pristine);
  for (let i = 0; i < png.data.length; i += 4) {
    const rgb = [png.data[i], png.data[i + 1], png.data[i + 2]];
    if (png.data[i + 3] && shipped.every((v, k) => v === rgb[k])) {
      to.forEach((v, k) => { png.data[i + k] = v; });
    }
  }
  const data = PNG.sync.write(png);
  if (cut) return writeFile(`${assets}/hero.png`, data.subarray(0, data.length / 2));
  await writeFile(`${assets}/hero.png.tmp`, data);
  return rename(`${assets}/hero.png.tmp`, `${assets}/hero.png`);
}

const port = await freePort();
const server = spawn(goje, ["dev", "-target", "web", "-addr", `127.0.0.1:${port}`, "-assets", assets, "./examples/hero"], {
  stdio: ["ignore", "pipe", "pipe"],
});
const exited = new Promise(resolve => server.once("exit", resolve));
let serving;
const started = new Promise((resolve, reject) => {
  serving = resolve;
  exited.then(code => reject(new Error(`goje dev exited with ${code} before it served`)));
});
let log = "";
for (const stream of [server.stdout, server.stderr]) {
  stream.on("data", chunk => {
    log += chunk;
    if (log.includes("serving http://")) serving();
  });
}

try {
  await Promise.race([started, new Promise((_, reject) => setTimeout(() => reject(new Error(`goje dev did not serve:\n${log}`)), 150_000))]);
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    await run(await browser.newPage({ viewport: { width: 800, height: 450 } }));
  } finally {
    await browser.close();
  }
} finally {
  server.kill("SIGINT");
  await exited;
}

/**
 * @param {import("playwright").Page} page - A page of the Hero dev server.
 */
async function run(page) {
  page.setDefaultTimeout(5_000);
  const messages = [];
  let loads = 0;
  page.on("console", message => messages.push(message.text()));
  page.on("load", () => loads++);
  await page.addInitScript(() => {
    window.frames = 0;
    const tick = () => { window.frames++; requestAnimationFrame(tick); };
    requestAnimationFrame(tick);
  });
  await page.goto(`http://127.0.0.1:${port}/`, { timeout: 15_000 });
  const canvas = page.locator("#goje");

  /** @returns {Promise<{ body: (c: number[]) => number, wall: number, is: (x: number, y: number, c: number[]) => boolean }>} The frame. */
  async function shoot() {
    const png = PNG.sync.read(await canvas.screenshot({ timeout: 2_000 }));
    const at = (x, y) => (Math.floor((y + 0.5) * png.height / height) * png.width + Math.floor((x + 0.5) * png.width / width)) * 4;
    const count = color => {
      let n = 0;
      for (let i = Math.floor(png.height * 0.15) * png.width * 4; i < png.data.length; i += 4) {
        if (color.every((v, k) => png.data[i + k] === v)) n++;
      }
      return n;
    };
    return {
      body: count,
      wall: wallColors.reduce((n, c) => n + count(c), 0),
      is: (x, y, color) => color.every((v, k) => png.data[at(x, y) + k] === v),
    };
  }
  /**
   * Poll frames in real time until one matches.
   * @param {string} description - What the failure message says was missing.
   * @param {(shot: Awaited<ReturnType<typeof shoot>>) => boolean} expected - Frame predicate.
   * @param {number} [timeout] - Milliseconds to keep going.
   */
  async function frame(description, expected, timeout = 10_000) {
    const deadline = Date.now() + timeout;
    do if (expected(await shoot())) return; while (Date.now() < deadline);
    assert.fail(`Hero did not show ${description}; the last frame had ${(await shoot()).wall} wall pixels\n${messages.join("\n")}`);
  }
  const fresh = shot => shot.is(15, 15, heart) && shot.is(12, 28, ready);
  const frames = () => page.evaluate(() => window.frames);
  const errors = () => messages.filter(m => m.includes("did not reload")).length;

  await frame("the title screen", shot => shot.is(5, 5, titleBackground), 30_000);
  await canvas.focus();
  await page.keyboard.press("Enter");
  await frame("a fresh game", fresh);
  await frame("the shipped hero", shot => shot.body(shipped) > 20);
  await page.evaluate(() => { window.sameDocument = true; });
  const framesBefore = await frames();

  // A repainted sheet shows in the running page.
  await repaint(blue);
  await frame("the hero repainted blue", shot => shot.body(blue) > 20 && shot.body(shipped) === 0);
  assert.ok(await page.evaluate(() => window.sameDocument === true) && loads === 1, "the page reloaded");
  assert.ok(await frames() > framesBefore, "the page stopped drawing frames");

  // A truncated file changes nothing and is reported once.
  await repaint(green, true);
  await frame("the failure in the console", () => errors() > 0, 10_000);
  await page.waitForTimeout(1_500);
  assert.equal(errors(), 1, `want the failure reported once:\n${messages.join("\n")}`);
  const kept = await shoot();
  assert.ok(kept.body(blue) > 20 && kept.body(green) === 0 && kept.body(shipped) === 0, "a truncated PNG changed the picture");

  // A valid file after it recovers.
  await repaint(green);
  await frame("the hero repainted green", shot => shot.body(green) > 20 && shot.body(blue) === 0);

  // A new wall waits for a restart.
  await page.keyboard.press("r");
  await frame("a fresh game after R", fresh);
  await page.waitForTimeout(300);
  const before = (await shoot()).wall;
  assert.ok(before > 5_000, `the arena shows ${before} wall pixels, want its walls`);
  const level = (await readFile(`${assets}/arena.json`, "utf8")).replace('"#..#...#..#"', '"#.##...#..#"');
  assert.ok(level.includes('"#.##...#..#"'), "the level edit did not apply");
  await writeFile(`${assets}/arena.json.tmp`, level);
  await rename(`${assets}/arena.json.tmp`, `${assets}/arena.json`);
  await page.waitForTimeout(1_500);
  const running = (await shoot()).wall;
  assert.ok(Math.abs(running - before) < before * 0.005, `the level changed before a restart: ${before} to ${running} wall pixels`);
  await page.keyboard.press("r");
  await frame("a fresh game after the second R", fresh);
  await frame(`more wall than the ${before} pixels before the edit after the restart`, shot => shot.wall > before * 1.01);
  assert.ok(await page.evaluate(() => window.sameDocument === true) && loads === 1, "the page reloaded");
  console.log("Hero hot-reload smoke passed in Chromium: a repainted hero in the running page, a truncated PNG " +
    "reported once and ignored, a repaint after it, and a new level only after a restart");
}
