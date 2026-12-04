/** @file Write the gallery screenshots of docs/images with the browser, by the same builds and inputs as the smokes. */

import { execFileSync } from "node:child_process";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

import { PNG } from "pngjs";

import { chromium } from "playwright";

import { label } from "./browser.mjs";
import { serveFontEditor } from "./font-editor-server.mjs";
import { serveLevelEditor } from "./level-editor-server.mjs";
import { servePixelArt } from "./pixel-art-server.mjs";
import { serveAssets, servePlayground } from "./playground-server.mjs";
import { serveSoundMaker } from "./sound-maker-server.mjs";
import { serveSpriteEditor } from "./sprite-editor-server.mjs";
import { serveTileMaker } from "./tile-maker-server.mjs";

const root = fileURLToPath(new URL("..", import.meta.url));
const images = join(root, "docs", "images");
const scratch = join(root, ".build", "gallery");
const go = process.env.GO ?? "go";
/**
 * Chromium flags that keep the pixels of an editor page the same from run to run. With GPU rasterization and
 * partial raster, the antialiased corners of rounded borders differed by one level in about one run in five,
 * and the choice stayed the same for a whole run. Plain software rasterization of whole tiles draws one result.
 * A game's canvas has no such corners, so only the editors use these flags.
 */
const rasterArgs = ["--disable-gpu-rasterization", "--disable-zero-copy", "--disable-partial-raster"];

/** Files of a `goje build` web directory. */
const buildRoutes = new Map([
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/wasm_exec.js", ["wasm_exec.js", "text/javascript; charset=utf-8"]],
  ["/game.wasm", ["game.wasm", "application/wasm"]],
  ["/manifest.webmanifest", ["manifest.webmanifest", "application/manifest+json"]],
  ["/icon-512.png", ["icon-512.png", "image/png"]],
]);

/**
 * Build a game's web output with `goje build`, as the Hero and Beacon smokes do.
 * @param {string} name - The game's name and its directory under .build/gallery.
 * @param {string} source - The game's directory, relative to the repository.
 * @returns {string} The web directory that `goje build` wrote.
 */
function buildGame(name, source) {
  execFileSync(join(scratch, "goje"), ["build", "-o", join(scratch, name), "-name", name, "-target", "web", source],
    { cwd: root, stdio: "inherit" });
  return join(scratch, name, "web");
}

/**
 * Whether a presented frame is more than one flat color, which is how a started game differs from a blank canvas.
 * @param {Buffer} png - A page screenshot.
 * @returns {boolean} Whether two pixels differ.
 */
function painted(png) {
  const { data } = PNG.sync.read(png);
  for (let i = 4; i < data.length; i += 4) if (data.readUInt32LE(i) !== data.readUInt32LE(0)) return true;
  return false;
}

/**
 * Open a page on a server and give a callback the page.
 * @param {import("node:http").Server} server - The listening server.
 * @param {import("playwright").Browser} browser - The running browser.
 * @param {string} path - Path and query to open.
 * @param {{ width: number, height: number, game?: boolean, touch?: boolean }} view - Fixed viewport. A game's clock is
 *   paused from the start, so that every frame is a function of how far the script advanced it.
 * @param {(page: import("playwright").Page) => Promise<void>} body - Drives the page to the frame to keep.
 * @returns {Promise<Buffer>} The page's screenshot afterward.
 */
async function shoot(server, browser, path, { width, height, game = false, touch = false }, body) {
  const page = await browser.newPage({ viewport: { width, height }, hasTouch: touch });
  page.setDefaultTimeout(8_000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  if (game) {
    await page.clock.install({ time: 0 });
    await page.clock.pauseAt(1_000);
  }
  await page.goto(`http://127.0.0.1:${server.address().port}${path}`, { timeout: 15_000 });
  if (game) {
    await page.addStyleTag({ content: "#goje { outline: none; }" }); // The focus ring is not part of the game.
    // The Wasm module loads in real time, so step page time until the first frame is drawn. Every
    // frame the game draws after that is a function of the page time that the script advances.
    for (let i = 0; i < 600 && !painted(await page.screenshot()); i++) await page.clock.runFor(17);
  }
  await body(page);
  if (errors.length > 0) throw new Error(`${path} raised: ${errors.join("; ")}`);
  return await page.screenshot();
}

/**
 * Move a mouse by logical game pixels, which the games draw at a whole multiple of the viewport.
 * @param {import("playwright").Page} page - A game page with a canvas.
 * @param {number} scale - CSS pixels per logical pixel.
 * @returns {{ click: (x: number, y: number, options?: object) => Promise<void>, press: (key: string) => Promise<void>,
 *   run: (ms: number) => Promise<void> }} Inputs that let the game see each one on its own tick.
 */
function inputs(page, scale) {
  const run = ms => page.clock.runFor(ms);
  return {
    run,
    click: async (x, y, options = {}) => {
      // The game reads input once a tick, so each step of a click gets its own ticks.
      await page.mouse.move(x * scale, y * scale);
      await run(34);
      await page.mouse.down(options);
      await run(34);
      await page.mouse.up(options);
      await run(34);
    },
    press: async key => {
      await page.keyboard.down(key);
      await run(34);
      await page.keyboard.up(key);
      await run(34);
    },
  };
}

/**
 * Select the authored courtyard's scout and order it past the wall, which shows its route around it.
 * @param {import("playwright").Page} page - The playground page.
 * @returns {Promise<void>} Resolves at a frame with the scout on its way.
 */
async function courtyard(page) {
  const { click, run } = inputs(page, 2);
  await click(184, 64);
  await click(248, 108, { button: "right" });
  await run(500);
}

/**
 * Select a scout of the skirmish, send it across the alarm line, and let the fight begin.
 * @param {import("playwright").Page} page - The playground page.
 * @returns {Promise<void>} Resolves at a frame of the fight.
 */
async function skirmish(page) {
  const { click, run } = inputs(page, 2);
  const screen = (x, y, height = 0) => [Math.floor(16 * (x - y) + 144), Math.floor(8 * (x + y) + 28 - height)];
  const [sx, sy] = screen(1.5, 2.5);
  await click(sx, sy - 7);
  const [gx, gy] = screen(6.5, 2.5);
  await click(gx, gy, { button: "right" });
  await run(1_500);
}

/**
 * Start the outpost, select every scout with a drag, and attack-move them.
 * @param {import("playwright").Page} page - The playground page.
 * @returns {Promise<void>} Resolves at a frame of the attack.
 */
async function outpost(page) {
  const { click, press, run } = inputs(page, 2);
  await click(160, 100); // Start on the title menu.
  await page.mouse.move(2, 26);
  await page.mouse.down();
  await page.mouse.move(636, 356, { steps: 4 });
  await page.mouse.up();
  await run(34);
  await press("a");
  await click(16 * (3.5 - 4.5) + 144, 8 * (3.5 + 4.5) + 20);
  await run(1_500);
}

/**
 * Tap two of Beacon's three beacons, which lights them.
 * @param {import("playwright").Page} page - The Beacon page.
 * @returns {Promise<void>} Resolves at a frame with two lit beacons.
 */
async function beacon(page) {
  const { click, run } = inputs(page, 5);
  await click(64, 32);
  await click(96, 32);
  await run(200);
}

/**
 * Start Hero from its title screen and let the first wave come.
 * @param {import("playwright").Page} page - The Hero page.
 * @returns {Promise<void>} Resolves at a frame of play.
 */
async function hero(page) {
  const { press, run } = inputs(page, 1);
  await page.locator("#goje").focus();
  await run(500); // The title takes no input in its first moments.
  await press("Enter");
  await page.keyboard.down("ArrowRight");
  await run(800);
  await page.keyboard.up("ArrowRight");
  await press("Space");
  await run(100);
}

/**
 * Scroll an element to the top of the page.
 * @param {import("playwright").Page} page - The editor page.
 * @param {string} selector - The first element that matches is scrolled.
 * @returns {Promise<void>} Resolves after the scroll.
 */
function scrollTo(page, selector) {
  return page.locator(selector).first().evaluate(element => window.scrollTo(0, element.getBoundingClientRect().top + scrollY - 16));
}

/**
 * Start the tutorial game from its title and walk the tomato along the top row to its first token.
 * @param {import("playwright").Page} page - The tutorial game's page.
 * @returns {Promise<void>} Resolves at a frame with a score.
 */
async function tutorial(page) {
  const { press, run } = inputs(page, 1);
  await page.locator("#goje").focus();
  await run(500);
  await press("Enter");
  await page.keyboard.down("ArrowRight");
  await run(3_600);
  await page.keyboard.up("ArrowRight");
  await run(100);
}

/**
 * Open the Beacon arena in the Level Builder.
 * @param {import("playwright").Page} page - The Level Builder page.
 * @returns {Promise<void>} Resolves when the board shows the level.
 */
async function levelBuilder(page) {
  await page.waitForFunction(() => !document.querySelector("#open").disabled);
  await page.locator("#open").setInputFiles(join(root, "examples", "beacon", "assets", "arena.json"));
  // The board is on the page before the file is read, so wait for the editor's own report that the level is open.
  await page.locator("#status", { hasText: "Opened arena.json" }).waitFor();
}

/**
 * Draw a tile with the pencil in three colors by mouse.
 * @param {import("playwright").Page} page - The Tile Maker page.
 * @returns {Promise<void>} Resolves when the strokes are drawn.
 */
async function tileMaker(page) {
  await page.getByText("Ready. Draw a tile or open a PNG.", { exact: true }).waitFor();
  const box = await page.getByRole("group", { name: "Tile editing grid" }).boundingBox();
  const cell = (x, y) => [box.x + box.width * (x + 0.5) / 32, box.y + box.height * (y + 0.5) / 16];
  for (const [color, row, from, to] of [["#44ae91", 4, 10, 21], ["#de7a42", 8, 6, 25], ["#386bb0", 11, 10, 21]]) {
    await page.getByLabel("Color", { exact: true }).fill(color);
    await page.mouse.move(...cell(from, row));
    await page.mouse.down();
    await page.mouse.move(...cell(to, row), { steps: 4 });
    await page.mouse.up();
  }
}

/**
 * Open the Hero-style sample sheet in the Pixel Art Maker.
 * @param {import("playwright").Page} page - The Pixel Art Maker page.
 * @returns {Promise<void>} Resolves when the sheet is open.
 */
async function pixelArt(page) {
  await page.locator("#status", { hasText: "Ready." }).waitFor();
  await page.locator("#file").setInputFiles(join(root, "sprite", "testdata", "tomato.png"));
  await page.locator("#status", { hasText: "Opened tomato.png" }).waitFor();
  await scrollTo(page, "#grid");
}

/**
 * Open the tomato sheet and its clips in the Sprite Clip Editor.
 * @param {import("playwright").Page} page - The Sprite Clip Editor page.
 * @returns {Promise<void>} Resolves when the clips are open.
 */
async function spriteEditor(page) {
  const status = page.locator("#status");
  await status.filter({ hasText: "Ready." }).waitFor();
  await page.locator("#png-file").setInputFiles(join(root, "sprite", "testdata", "tomato.png"));
  await page.locator("#json-file").setInputFiles(join(root, "sprite", "testdata", "tomato.json"));
  await page.locator("#open").click();
  await status.filter({ hasText: "Opened tomato.png and tomato.json" }).waitFor();
  await page.locator("#clip").selectOption("1");
  await scrollTo(page, "h2");
}

/**
 * Wait for the Sound Maker's first effect.
 * @param {import("playwright").Page} page - The Sound Maker page.
 * @returns {Promise<void>} Resolves when the editor is ready.
 */
async function soundMaker(page) {
  await page.locator("#status", { hasText: "Ready." }).waitFor();
}

/**
 * Open the built-in font in the Font Editor and select a letter.
 * @param {import("playwright").Page} page - The Font Editor page.
 * @returns {Promise<void>} Resolves when the glyph is shown.
 */
async function fontEditor(page) {
  await page.locator("#status", { hasText: "Ready." }).waitFor();
  await page.getByRole("button", { name: "Built-in font", exact: true }).click();
  await page.getByLabel("Character").fill("G");
  await page.getByLabel("Character").blur(); // A blinking caret would change from run to run.
}

/**
 * Entries in the order of the gallery. A game has `serve` and `drive`, with a `view`; a tool has them the same
 * way but is not clocked. Each `serve` starts a server on port 0 and returns it.
 * @type {{ name: string, serve: () => Promise<import("node:http").Server>, path?: string,
 *   view: { width: number, height: number, game?: boolean, touch?: boolean },
 *   drive: (page: import("playwright").Page) => Promise<void> }[]}
 */
const entries = [
  { name: "beacon", serve: () => serveAssets(0, buildGame("beacon", "./examples/beacon"), buildRoutes),
    view: { width: 800, height: 640, game: true, touch: true }, drive: beacon },
  { name: "courtyard", serve: () => servePlayground(0),
    view: { width: 640, height: 400, game: true }, drive: courtyard },
  { name: "outpost", serve: () => servePlayground(0), path: "/?fixture=outpost",
    view: { width: 640, height: 400, game: true }, drive: outpost },
  { name: "skirmish", serve: () => servePlayground(0), path: "/?fixture=skirmish",
    view: { width: 640, height: 400, game: true }, drive: skirmish },
  { name: "hero", serve: () => serveAssets(0, buildGame("hero", "./examples/hero"), buildRoutes),
    view: { width: 800, height: 450, game: true }, drive: hero },
  { name: "tutorial", serve: () => serveAssets(0, buildGame("tutorial", "./examples/tutorial/step6"), buildRoutes),
    view: { width: 672, height: 432, game: true }, drive: tutorial },
  { name: "level-builder", serve: () => serveLevelEditor(0), view: { width: 800, height: 700 }, drive: levelBuilder },
  { name: "tile-maker", serve: () => serveTileMaker(0), view: { width: 800, height: 700 }, drive: tileMaker },
  { name: "pixel-art-maker", serve: () => servePixelArt(0), view: { width: 800, height: 700 }, drive: pixelArt },
  { name: "sprite-clip-editor", serve: () => serveSpriteEditor(0), view: { width: 800, height: 700 }, drive: spriteEditor },
  { name: "sound-maker", serve: () => serveSoundMaker(0), view: { width: 800, height: 700 }, drive: soundMaker },
  { name: "font-editor", serve: () => serveFontEditor(0), view: { width: 800, height: 900 }, drive: fontEditor },
];

await mkdir(images, { recursive: true });
await mkdir(scratch, { recursive: true });
execFileSync(go, ["build", "-o", join(scratch, "goje"), "./cmd/goje"], { cwd: root, stdio: "inherit" });
const only = process.argv.slice(2);
let version = "";
for (const entry of entries) {
  if (only.length > 0 && !only.includes(entry.name)) continue;
  // Each entry has a browser of its own, so that one entry cannot change the state of the next.
  const browser = await chromium.launch({ timeout: 15_000, args: entry.view.game ? [] : rasterArgs });
  const server = await entry.serve();
  try {
    version = label(browser);
    const png = await shoot(server, browser, entry.path ?? "/", entry.view, entry.drive);
    await writeFile(join(images, `${entry.name}.png`), png);
    console.log(`${entry.name}.png ${png.length} bytes`);
  } finally {
    // The browser goes first: a server waits for the connections that the browser keeps open.
    await browser.close();
    await promisify(server.close.bind(server))();
  }
}
console.log(`Gallery written with ${version}`);
