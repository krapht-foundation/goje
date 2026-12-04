/** @file Play Hero's `goje build` web output in Chromium with real keyboard and touch input. */

import assert from "node:assert/strict";
import { promisify } from "node:util";

import { PNG } from "pngjs";

import { label, launch } from "./browser.mjs";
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
/** The tomato's eye white and pupil. Its art looks to the right, with each pupil right of its white. */
const eyeWhite = [244, 241, 235, 255], pupil = [36, 38, 46, 255];
/** The pause menu's border and text. Its text is the only pure white once the game is dimmed. */
const menuBorder = [196, 206, 228, 255], menuText = [255, 255, 255, 255];
/** The touch buttons, as logical rectangles: [x, y, width, height]. */
const attackButton = [394, 178, 76, 76], dashButton = [322, 202, 60, 52];
/** The title screen's background, which nothing else in the game fills the corner with. */
const titleBackground = [10, 16, 26, 255];
/** The game ignores restart buttons this long after an ending, in milliseconds (30 ticks). */
const restartDelay = 600;

const [directory, autopilotDirectory] = process.argv.slice(2);
if (!directory || !autopilotDirectory || process.argv.length !== 4) {
  throw new Error("Usage: node scripts/smoke-hero.mjs WEB_DIRECTORY AUTOPILOT_WEB_DIRECTORY");
}

/** The running browser's name and version, set by `withPage`. */
let passedBy = "";
/** @param {string} message - What passed, printed with the browser that ran it. */
const pass = message => console.log(`${message} [${passedBy}]`);

/**
 * Open a page of a web build and run a check on it, then release the server and browser.
 * @param {string} root - The web build's directory.
 * @param {(page: import("playwright").Page) => Promise<void>} check - The check to run.
 * @param {boolean} [stepped] - Whether the page's clock is paused until the check advances it.
 */
async function withPage(root, check, stepped = false) {
  const server = await serveAssets(0, root, routes);
  try {
    const browser = await launch();
    passedBy = label(browser);
    try {
      // The page is 16:9 like the game, so the canvas is not letterboxed.
      const page = await browser.newPage({ viewport: { width: 800, height: 450 }, hasTouch: true });
      page.setDefaultTimeout(5_000);
      // Count the Web Audio sources the page starts, which is one for each sound cue it plays.
      await page.addInitScript(() => {
        window.audioStarts = 0;
        const start = AudioBufferSourceNode.prototype.start;
        AudioBufferSourceNode.prototype.start = function (...args) {
          window.audioStarts++;
          return start.apply(this, args);
        };
      });
      if (stepped) {
        // The game reads time only from the page's clock, so a paused clock makes every frame
        // the check sees a function of how far the check advanced it, and not of how fast the
        // machine screenshots. Install it before the page loads so the game never sees the real one.
        await page.clock.install({ time: 0 });
        await page.clock.pauseAt(1_000);
      }
      await page.goto(`http://127.0.0.1:${server.address().port}/`, { timeout: 15_000 });
      await check(page);
    } finally {
      await browser.close();
    }
  } finally {
    await promisify(server.close.bind(server))();
  }
}

await withPage(directory, play, true);
await withPage(directory, rebind);
await withPage(autopilotDirectory, win);

/**
 * The canvas, its presented frames, and a way to wait for one.
 * @param {import("playwright").Page} page - The Hero page.
 * @param {boolean} [stepped] - Whether the page's clock is paused, so that waiting means advancing it.
 */
function tools(page, stepped = false) {
  const canvas = page.locator("#goje");

  /**
   * @returns {Promise<{ is: (x: number, y: number, color: number[]) => boolean, bright: () => number,
   *   colors: (x: number, y: number, w: number, h: number) => number,
   *   count: (x: number, y: number, w: number, h: number, color: number[]) => number,
   *   raw: Buffer }>}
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
      // How many pixels of one color the rectangle holds.
      count: (x, y, w, h, color) => {
        let n = 0;
        for (let py = Math.floor(y * png.height / height); py < Math.ceil((y + h) * png.height / height); py++) {
          for (let px = Math.floor(x * png.width / width); px < Math.ceil((x + w) * png.width / width); px++) {
            const i = (py * png.width + px) * 4;
            if (color.every((channel, c) => png.data[i + c] === channel)) n++;
          }
        }
        return n;
      },
      raw: png.data,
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
   * Wait for a presented frame that matches. On a stepped page this advances the clock by `step`
   * milliseconds between frames, and `timeout` counts the game's time. Otherwise it polls in real time.
   * @param {string} description - Expected state for the failure message.
   * @param {(shot: Awaited<ReturnType<typeof shoot>>) => boolean} expected - Frame predicate.
   * @param {number} [timeout] - Milliseconds to keep going.
   * @param {number} [step] - Milliseconds of game time between frames on a stepped page.
   */
  async function frame(description, expected, timeout = 5_000, step = 16) {
    if (stepped) {
      for (let elapsed = 0; elapsed <= timeout; elapsed += step) {
        if (expected(await shoot())) return;
        await page.clock.runFor(step);
      }
    } else {
      const deadline = Date.now() + timeout;
      do if (expected(await shoot())) return; while (Date.now() < deadline);
    }
    assert.fail(`Hero did not show ${description}`);
  }
  /**
   * Let time pass.
   * @param {number} ms - Milliseconds of game time on a stepped page, real time otherwise.
   */
  const wait = ms => stepped ? page.clock.runFor(ms) : page.waitForTimeout(ms);
  return { canvas, shoot, frame, wait };
}

/**
 * @param {import("playwright").Page} page - The Hero page.
 */
async function play(page) {
  const { canvas, shoot, frame, wait } = tools(page, true);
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
    await wait(400); // A swing or dash in progress ignores new commands.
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
    await wait(400);
    await act();
    await frame(`the dash meter emptied after a ${how} dash`, shot => !shot.is(12, 28, ready), 1_000);
    await frame("the dash meter ready again", shot => shot.is(12, 28, ready), 3_000, 50);
  }

  await frame("the title screen", shot => shot.is(5, 5, titleBackground) && !shot.is(15, 15, heart), 10_000, 50);
  await canvas.focus();
  await page.keyboard.press("Enter"); // Play.
  await frame("a fresh game with full health and a ready dash", fresh, 10_000, 50);
  // The label at the top right sits on the plain background. Multisampling would blend the
  // edges of its glyphs with their neighbors in the font image and add more colors.
  await frame("a wave label of only text and background colors", shot => shot.colors(408, 6, 64, 16) === 2);
  await canvas.focus();
  await swing("Space", () => page.keyboard.press("Space"));
  await dash("Shift", () => page.keyboard.press("Shift"));
  await swing("touch", () => tap(attackButton));
  await dash("touch", () => tap(dashButton));

  // Sound: each cue starts one Web Audio source. The first trusted key press unlocks audio, and
  // a request before it is dropped, so an unrelated key unlocks it. The checks run in a fresh
  // round's first second, before the first wave's own cue.
  const starts = () => page.evaluate(() => window.audioStarts);
  const restart = async () => {
    await page.keyboard.press("r");
    await frame("a fresh game after R", fresh);
  };
  await restart();
  await page.keyboard.press("x");
  // Web Audio runs in real time even while the page's clock is paused. Give the unlocked audio
  // context its real time now, so that the game time the sound checks spend does not depend on it.
  await page.waitForTimeout(300);
  // A sound still needs a little real time to reach the counter, so step both until the count
  // arrives, then step on to prove that no second sound follows.
  const settle = async (count, message) => {
    for (let i = 0; i < 150 && await starts() < count; i++) {
      await wait(16);
      await page.waitForTimeout(20);
    }
    await wait(300);
    await page.waitForTimeout(50);
    assert.equal(await starts(), count, message);
  };
  const base = await starts();
  await page.keyboard.press("Space");
  await settle(base + 1, "a swing did not start exactly one sound");
  await wait(450); // The swing ignores a dash until it ends, after 300 ms.
  await page.keyboard.press("Shift");
  await settle(base + 2, "a dash did not start exactly one sound");

  // Focus: a key that is still down when the page loses focus must not keep steering the hero.
  // Frames stop changing once the hero stops and the camera settles; they never do while it runs.
  /**
   * Wait for two frames in a row that match.
   * @param {boolean} still - Whether to wait for a hero that stands still, or for one that moves.
   * @param {number} timeout - Milliseconds of game time to keep going.
   */
  async function standing(still, timeout) {
    let last = (await shoot()).raw;
    for (let elapsed = 0; elapsed < timeout; elapsed += 33) {
      await wait(33);
      const next = (await shoot()).raw;
      if (last.equals(next) === still) return;
      last = next;
    }
    assert.fail(still ? "the hero kept moving after the page lost focus" : "the hero did not move");
  }
  await restart();

  // Mirroring: the art looks right, so a hero that faced right shows each pupil right of its eye
  // white, and one that faced left shows it left. The first wave has not started, so every eye
  // under the HUD is the hero's.
  /**
   * Hold a key, release it, and count pupils that touch an eye white on one side or the other.
   * @param {string} key - Key that turns the hero.
   * @returns {Promise<{ right: number, left: number }>} Pupil pixels with a white to their left or right.
   */
  async function look(key) {
    await page.keyboard.down(key);
    await wait(150);
    await page.keyboard.up(key);
    await wait(300);
    const shot = await shoot();
    let right = 0, left = 0;
    for (let y = 40; y < height; y++) {
      for (let x = 1; x < width - 1; x++) {
        if (!shot.is(x, y, pupil)) continue;
        if (shot.is(x - 1, y, eyeWhite)) right++;
        if (shot.is(x + 1, y, eyeWhite)) left++;
      }
    }
    return { right, left };
  }
  const faceRight = await look("d"), faceLeft = await look("a");
  assert.ok(faceRight.right > 5 && faceRight.left === 0, `a hero facing right is not drawn as the art: ${JSON.stringify(faceRight)}`);
  assert.ok(faceLeft.left > 5 && faceLeft.right === 0, `a hero facing left is not mirrored: ${JSON.stringify(faceLeft)}`);
  await restart();

  // The pause menu, in two languages: a panel with text, and no text outside the panel, where a long
  // translation would spill if it did not wrap.
  /**
   * Find the menu panel by its border color, and count text pixels inside it and just outside.
   * @returns {Promise<{ panel: boolean, text: number, overflow: number }>} What the frame shows.
   */
  async function menuLook() {
    const shot = await shoot();
    let left = width, right = -1, top = height, bottom = -1;
    for (let y = 0; y < height; y++) {
      for (let x = 0; x < width; x++) {
        if (!shot.is(x, y, menuBorder)) continue;
        left = Math.min(left, x); right = Math.max(right, x);
        top = Math.min(top, y); bottom = Math.max(bottom, y);
      }
    }
    if (right < 0) return { panel: false, text: 0, overflow: 0 };
    let text = 0, overflow = 0;
    for (let y = top; y <= bottom; y++) {
      for (let x = Math.max(left - 12, 0); x <= Math.min(right + 12, width - 1); x++) {
        if (!shot.is(x, y, menuText)) continue;
        if (x >= left && x <= right) text++; else overflow++;
      }
    }
    return { panel: true, text, overflow };
  }
  // The last touch left the pointer over where the menu opens, and a menu selects the item under a
  // pointer that has moved, so park it in a corner first.
  await page.mouse.move(2, 2);
  await page.keyboard.press("Escape");
  await wait(100);
  const english = await menuLook();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await wait(100);
  const indonesian = await menuLook();
  for (const [name, look] of [["English", english], ["Indonesian", indonesian]]) {
    assert.ok(look.panel && look.text > 100 && look.overflow === 0,
      `the ${name} menu shows ${JSON.stringify(look)}, want a panel with text and none outside it`);
  }
  assert.notEqual(english.text, indonesian.text, "the menu text did not change with the language");
  await page.keyboard.press("Escape");
  await frame("the game back after closing the menu", fresh);
  await page.keyboard.press("Escape");
  await wait(100);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter"); // Back to English for the rest of the run.
  await wait(100);
  await page.keyboard.press("Escape");
  await frame("the game back after the second close", fresh);
  await restart();

  await page.keyboard.down("d");
  await standing(false, 2_000);
  await canvas.evaluate(el => el.blur());
  await canvas.focus();
  await standing(true, 2_000);
  await page.keyboard.up("d");
  await page.keyboard.down("d");
  await standing(false, 2_000);
  await page.keyboard.up("d");

  // An idle hero loses; each ending restarts from its own confirm: a key, then a touch.
  const lose = async () => {
    await frame("every heart empty after the loss", shot => shot.is(15, 15, emptyHeart), 30_000, 250);
    await wait(restartDelay);
  };
  const before = await starts();
  await lose();
  assert.ok(await starts() >= before + 2, "a loss did not start its sounds");
  await page.keyboard.press("Enter");
  await frame("a fresh game after Enter", fresh);
  await lose();
  await tap(attackButton);
  await frame("a fresh game after a touch", fresh);
  pass("Hero web smoke passed: first frame, clean text, Space and touch swings, Shift and touch dashes, " +
    "a sound for each swing, dash, and loss, a hero mirrored to face either way, a pause menu in two languages with no text outside its panel, held keys released on focus loss, a loss, Enter restart, and " +
    "touch restart");
}

/**
 * Rebind the attack key from the pause menu's options, and reload the page: the new key still
 * swings and the old one does not, because the binding was saved in local storage.
 * @param {import("playwright").Page} page - The Hero page, in real time.
 */
async function rebind(page) {
  const { canvas, frame, wait } = tools(page);
  const fresh = shot => shot.is(15, 15, heart) && shot.is(12, 28, ready);
  const title = shot => shot.is(5, 5, titleBackground) && !shot.is(15, 15, heart);
  const start = async () => {
    await frame("the title screen", title, 10_000);
    await canvas.focus();
    await page.keyboard.press("Enter");
    await frame("a fresh game", fresh, 10_000);
  };
  /**
   * Restart, press a key in the first second of the new game, and report whether it started a
   * sound, which only a swing does that early. The first key press of the page unlocks audio.
   * @param {string} key - The key.
   * @returns {Promise<boolean>} Whether the key swung.
   */
  const swings = async key => {
    await page.keyboard.press("r");
    await frame("a fresh game after R", fresh);
    const before = await page.evaluate(() => window.audioStarts);
    await page.keyboard.press(key);
    await page.waitForTimeout(400);
    return await page.evaluate(() => window.audioStarts) > before;
  };

  // A page in real time can fit two key presses in one tick, and a tick sees a key once, so each press waits.
  const press = async key => {
    await page.keyboard.press(key);
    await wait(80);
  };
  await start();
  assert.ok(await swings("Space"), "Space does not swing before the rebind");
  await press("Escape");
  await press("ArrowDown");
  await press("ArrowDown");
  await press("Enter"); // Options.
  await press("ArrowDown"); // The attack item.
  await press("Enter");
  await wait(200); // The capture waits for the keys to be released.
  await press("f");
  assert.ok(await page.evaluate(() => Object.keys(localStorage).some(key => key.includes("hero"))),
    "the rebind was not saved");
  await press("Escape"); // Out of the options.
  await press("Escape"); // Out of the pause menu.
  assert.ok(await swings("f"), "F does not swing after the rebind");
  assert.ok(!await swings("Space"), "Space still swings after the rebind");

  await page.reload();
  await start();
  assert.ok(await swings("f"), "F does not swing after a reload");
  assert.ok(!await swings("Space"), "Space swings after a reload");
  pass("Hero rebind smoke passed: the title screen, the options from the pause menu, a rebound attack key, and the key kept after a reload");
}

/**
 * The autopilot build plays a whole game itself. It must reach the victory banner and never the defeat one.
 * @param {import("playwright").Page} page - The autopilot build's page.
 */
async function win(page) {
  const { frame } = tools(page);
  // The win banner's title is 3 times the font size in amber. A lost game empties every heart, so
  // the first heart tells the two endings apart even where the tomato's red is under the title.
  const title = [130, 111, 220, 24];
  await frame("the victory banner", shot => {
    assert.ok(!shot.is(15, 15, emptyHeart), "the autopilot lost");
    return shot.count(...title, ready) > 50 && shot.is(15, 15, heart);
  }, 60_000);
  pass("Hero autopilot smoke passed: the browser build won a whole game");
}
