/** @file Author the tomato's clips in the Pixel Art Maker alone and keep its exact sheet and JSON downloads for the games. */

import assert from "node:assert/strict";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

import { chromium } from "playwright";
import { PNG } from "pngjs";

import { servePixelArt } from "./pixel-art-server.mjs";

const tomato = PNG.sync.read(await readFile(fileURLToPath(new URL("../sprite/testdata/tomato.png", import.meta.url))));
const original = JSON.parse(await readFile(fileURLToPath(new URL("../sprite/testdata/tomato.json", import.meta.url)), "utf8"));
const cyan = [22, 216, 255, 255];
// Every frame of the sheet is a cell of this canvas, placed so each frame's own pivot lands on (13, 24).
const canvas = { width: 26, height: 24, pivotX: 13, pivotY: 24 };

/**
 * Cut a source frame out of the tomato sheet into a full-canvas cel.
 * @param {{x: number, y: number, width: number, height: number, pivotX: number, pivotY: number}} frame - Source rectangle.
 * @returns {PNG} The cel with the frame at its pivot-aligned offset.
 */
function cel(frame) {
  const out = new PNG({ width: canvas.width, height: canvas.height });
  PNG.bitblt(tomato, out, frame.x, frame.y, frame.width, frame.height, canvas.pivotX - frame.pivotX, canvas.pivotY - frame.pivotY);
  return out;
}

/** @returns {Buffer} A project file holding the tomato's two clips as layered frames, without the cyan stripe. */
function projectFile() {
  return Buffer.from(JSON.stringify({
    version: 1,
    width: canvas.width,
    height: canvas.height,
    pivotX: canvas.pivotX,
    pivotY: canvas.pivotY,
    palette: [],
    layers: [{ name: "body", visible: true }],
    clips: original.clips.map((/** @type {{name: string, frames: any[]}} */ clip) => ({
      name: clip.name,
      frames: clip.frames.map(frame => ({ ticks: frame.ticks, cels: [PNG.sync.write(cel(frame)).toString("base64")] })),
    })),
  }));
}

/**
 * Paint the hop, set its duration, and download the sheet.
 * @param {import("playwright").Page} page - Isolated page with downloads enabled.
 * @param {string} output - Directory that receives tomato.png and tomato.json.
 * @returns {Promise<void>} Resolves after validating and saving both downloads.
 */
async function author(page, output) {
  await page.locator("#file").setInputFiles({ name: "tomato.goje-art.json", mimeType: "application/json", buffer: projectFile() });
  await page.locator("#status", { hasText: "Opened tomato.goje-art.json." }).waitFor();
  assert.equal(await page.locator("#name").inputValue(), "tomato");
  await page.locator("#clip-1").click();
  await page.locator("#frame-1").click();

  // The two-row stripe stays visible when the courtyard draws the sprite at 0.75×.
  // It leaves the eyes, outline, and open space below the hop unchanged.
  await page.locator("#color").fill("#16d8ff");
  await page.locator("#grid").scrollIntoViewIfNeeded();
  const box = await page.locator("#grid").boundingBox();
  assert.ok(box);
  const hop = original.clips[1].frames[1];
  const offset = canvas.pivotX - hop.pivotX;
  for (const row of [14, 15]) {
    const y = box.y + (row + 0.5) * box.height / canvas.height;
    await page.mouse.move(box.x + (84 - hop.x + offset + 0.5) * box.width / canvas.width, y);
    await page.mouse.down();
    await page.mouse.move(box.x + (87 - hop.x + offset + 0.5) * box.width / canvas.width, y);
    await page.mouse.up();
  }
  // The hop takes twice its time, and goes first, as in the Sprite Clip Editor flow.
  await page.locator("#ticks").fill("16");
  await page.locator("#ticks").press("Enter");
  await page.locator("#frame-left").click();

  const pending = [
    page.waitForEvent("download", event => event.suggestedFilename() === "tomato.png"),
    page.waitForEvent("download", event => event.suggestedFilename() === "tomato.json"),
  ];
  await page.getByRole("button", { name: "Download sheet and clips", exact: true }).click();
  const [pngBytes, jsonBytes] = await Promise.all(pending.map(async download => readFile(await (await download).path())));
  const sheet = PNG.sync.read(pngBytes);
  const clips = JSON.parse(jsonBytes.toString("utf8"));

  // Every exported frame is the intended cel, and the clips keep their order and durations.
  const [windup, , landing] = original.clips[1].frames;
  const intended = new Map();
  assert.deepEqual(clips.clips.map((/** @type {{name: string}} */ clip) => clip.name), ["idle", "move"]);
  assert.deepEqual(clips.clips[0].frames.map((/** @type {{ticks: number}} */ frame) => frame.ticks), [114, 6]);
  assert.deepEqual(clips.clips[1].frames.map((/** @type {{ticks: number}} */ frame) => frame.ticks), [16, 4, 4]);
  const frames = [original.clips[0].frames[0], original.clips[0].frames[1], hop, windup, landing];
  clips.clips.flatMap((/** @type {{frames: any[]}} */ clip) => clip.frames).forEach((/** @type {any} */ frame, /** @type {number} */ i) => {
    assert.deepEqual([frame.width, frame.height, frame.pivotX, frame.pivotY], [26, 24, 13, 24]);
    const want = cel(frames[i]);
    if (frames[i] === hop) for (let row = 14; row <= 15; row++) for (let x = 11; x <= 14; x++) want.data.set(cyan, (row * 26 + x) * 4);
    intended.set(`${frame.x},${frame.y}`, want.data);
    const got = Buffer.alloc(26 * 24 * 4);
    for (let row = 0; row < 24; row++) sheet.data.copy(got, row * 26 * 4, ((frame.y + row) * sheet.width + frame.x) * 4, ((frame.y + row) * sheet.width + frame.x + 26) * 4);
    assert.deepEqual(got, want.data, `frame ${i} is the intended cel`);
  });
  assert.equal(intended.size, 4, "the landing is the first idle pose, so it shares that rectangle");
  assert.deepEqual(clips.clips[1].frames[2], { ...clips.clips[0].frames[0], ticks: 4 });
  await writeFile(join(output, "tomato.png"), pngBytes, { flag: "wx" });
  await writeFile(join(output, "tomato.json"), jsonBytes, { flag: "wx" });
}

const output = process.argv[2];
if (!output || process.argv.length > 3) throw new Error("Usage: node scripts/smoke-pixel-art-sheet.mjs ROUNDTRIP_DIR");

const server = await servePixelArt(0);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const page = await browser.newPage({ acceptDownloads: true });
    page.setDefaultTimeout(8_000);
    await page.goto(`http://127.0.0.1:${server.address().port}/`);
    await page.locator("#status", { hasText: "Ready." }).waitFor();
    await author(page, output);
    console.log("Pixel Art Maker exported the tomato's sheet and clips directly");
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
