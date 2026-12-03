/** @file Re-author Hero's swing hitbox and move step event in the Sprite Clip Editor, and write the export. */

import assert from "node:assert/strict";
import { readFile, writeFile } from "node:fs/promises";
import { promisify } from "node:util";

import { chromium } from "playwright";

import { serveSpriteEditor } from "./sprite-editor-server.mjs";

const [assets, output] = process.argv.slice(2);
if (!assets || !output || process.argv.length !== 4) {
  throw new Error("Usage: node scripts/smoke-hero-clip-roundtrip.mjs HERO_ASSETS_DIRECTORY OUTPUT_JSON");
}
const shipped = await readFile(`${assets}/hero.json`);

// The bare sheet is Hero's own, without the step event and the hit hitbox.
const bare = JSON.parse(shipped.toString("utf8"));
const clipOf = (/** @type {string} */ name) => bare.clips.findIndex((/** @type {{ name: string }} */ c) => c.name === name);
const move = clipOf("move"), swing = clipOf("swing");
const stripped = [bare.clips[move].frames[0].events, bare.clips[swing].frames[1].hitboxes];
assert.deepEqual(stripped[0], ["step"]);
assert.deepEqual(stripped[1].map((/** @type {{ name: string }} */ b) => b.name), ["hit"]);
const box = stripped[1][0];
delete bare.clips[move].frames[0].events;
delete bare.clips[swing].frames[1].hitboxes;
for (const clip of bare.clips) for (const frame of clip.frames) assert.ok(!frame.events && !frame.hitboxes, "only the step event and the hit hitbox are stripped");
bare.version = 1;

const server = await serveSpriteEditor(0);
try {
  const browser = await chromium.launch({ timeout: 15_000 });
  try {
    const page = await browser.newPage({ acceptDownloads: true });
    page.setDefaultTimeout(8_000);
    await page.goto(`http://127.0.0.1:${server.address().port}/`);
    const status = page.locator("#status");
    await status.filter({ hasText: "Ready." }).waitFor();
    await page.locator("#png-file").setInputFiles(`${assets}/hero.png`);
    await page.locator("#json-file").setInputFiles({ name: "hero.json", mimeType: "application/json", buffer: Buffer.from(JSON.stringify(bare)) });
    await page.locator("#open").click();
    await status.filter({ hasText: "Opened hero.png" }).waitFor();
    assert.deepEqual(await page.locator("#event option").allTextContents(), []);

    // The step event, on the move clip's first frame, by keyboard.
    await page.locator("#clip").selectOption(String(move));
    await page.locator("#frame").selectOption("0");
    await page.locator("#event-name").fill("step");
    await page.locator("#add-event").press("Enter");
    assert.deepEqual(await page.locator("#event option").allTextContents(), ["1: step"]);

    // The hit hitbox, on the swing clip's second frame: add it, then set its rectangle by fields.
    await page.locator("#clip").selectOption(String(swing));
    await page.locator("#frame").selectOption("1");
    assert.deepEqual(await page.locator("#hitbox option").allTextContents(), []);
    await page.locator("#hitbox-name").fill(box.name);
    await page.locator("#add-hitbox").press("Enter");
    for (const key of ["x", "y", "width", "height"]) await page.locator(`#hitbox-${key}`).fill(String(box[key]));
    await page.locator("#apply-hitbox").press("Enter");
    assert.deepEqual(await page.locator("#hitbox option").allTextContents(), [`1: ${box.name}, x ${box.x}, y ${box.y}, ${box.width}×${box.height}`]);

    const pending = page.waitForEvent("download");
    await page.locator("#export").click();
    const exported = await readFile(await (await pending).path());
    // The editor encodes with the same encoder that wrote Hero's file, so the bytes match.
    assert.ok(exported.equals(shipped), "the re-authored export is byte-identical to Hero's shipped hero.json");
    await writeFile(output, exported);
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
console.log("Hero clip round trip passed: the re-authored swing hitbox and move event match Hero's shipped hero.json");
