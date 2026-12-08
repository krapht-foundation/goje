/** @file Record what Hero's page sends to the audio device and compare it with the Go mixer's output of the same cues. */

import assert from "node:assert/strict";
import { promisify } from "node:util";

import { isChromium, label, launch, skip } from "./browser.mjs";
import { serveAssets } from "./playground-server.mjs";

/** @type {Map<string, [string, string]>} Files of a `goje build` web directory. */
const routes = new Map([
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/wasm_exec.js", ["wasm_exec.js", "text/javascript; charset=utf-8"]],
  ["/game.wasm", ["game.wasm", "application/wasm"]],
  ["/manifest.webmanifest", ["manifest.webmanifest", "application/manifest+json"]],
  ["/icon-512.png", ["icon-512.png", "image/png"]],
]);

/**
 * The largest difference between a sample the page rendered and the Go mixer's, as a fraction of full scale.
 * The mixer scales a 16-bit sample by a float32 gain; Web Audio scales the same float32 sample by float32 gain
 * nodes (a source gain, then the equal-power panner), so the two may differ in the last bits of a float32, which
 * is about 6e-8 at full scale and much less below it. The bound is 2^-16, half of one 16-bit step, so a sample
 * that is wrong by even one step of the cue's own resolution fails.
 */
const tolerance = 2 ** -16;
/** Frames of exact silence that end a segment of the script: the script leaves at least 30 ticks (0.5 s). */
const silentFrames = 12_000;

/**
 * Install a software tap on the page's audio output without replacing it.
 * Everything that is connected to the destination goes through a gain of 1 that the tap also records,
 * so the samples are those the page's graph renders after every cue's gain and pan.
 * @param {number} rate - Sample rate to force on the audio context, which is the cues' own rate so that no resampler is involved.
 */
function tapAudio(rate) {
  const tap = { left: [], right: [], recorder: null, starts: 0 };
  Object.defineProperty(window, "heroAudioTap", { value: tap });
  const connect = AudioNode.prototype.connect;
  const start = AudioBufferSourceNode.prototype.start;
  // The worklet runs on the audio thread and posts every block in order, so a busy page cannot drop samples.
  const processor = `registerProcessor("goje-tap", class extends AudioWorkletProcessor {
    process(inputs) {
      const [left, right] = inputs[0];
      const silent = new Float32Array(128);
      this.port.postMessage([left ? left.slice() : silent, (right ?? left)?.slice() ?? silent]);
      return true;
    }
  });`;
  const Context = window.AudioContext;
  window.AudioContext = class extends Context {
    /** @param {AudioContextOptions} [options] - Options the game asked for. */
    constructor(options) {
      super({ ...options, sampleRate: rate });
      tap.rate = this.sampleRate;
      const bus = this.createGain();
      tap.bus = bus;
      connect.call(bus, this.destination);
      const module = URL.createObjectURL(new Blob([processor], { type: "text/javascript" }));
      this.audioWorklet.addModule(module).then(() => {
        const recorder = new AudioWorkletNode(this, "goje-tap", { outputChannelCount: [2] });
        recorder.port.onmessage = ({ data: [left, right] }) => {
          tap.left.push(left);
          tap.right.push(right);
        };
        connect.call(recorder, this.destination);
        connect.call(bus, recorder);
        tap.recorder = recorder;
      });
    }
  };
  AudioNode.prototype.connect = function (target, ...rest) {
    return connect.call(this, target instanceof AudioDestinationNode && tap.bus ? tap.bus : target, ...rest);
  };
  AudioBufferSourceNode.prototype.start = function (...args) {
    tap.starts++;
    return start.apply(this, args);
  };
}

/**
 * Split what the page rendered into the script's segments and compare each with the Go mixer's output of its cues.
 * Runs in the page, where the reference and the samples are.
 * @param {{ limit: number, silence: number }} options - The largest difference a sample may have, and the frames of exact silence that end a segment.
 * @returns {{ frames: number, expected: number, worst: number, at: number }[]} One result per segment found.
 */
function compareSegments({ limit, silence }) {
  const flat = chunks => {
    const out = new Float32Array(chunks.length * 128);
    chunks.forEach((chunk, i) => out.set(chunk, i * 128));
    return out;
  };
  const left = flat(window.heroAudioTap.left), right = flat(window.heroAudioTap.right);
  const results = [];
  let at = 0;
  while (at < left.length) {
    while (at < left.length && left[at] === 0 && right[at] === 0) at++;
    if (at === left.length) break;
    // The segment ends at its last sound before a run of silence.
    let end = at, quiet = 0;
    for (let i = at; i < left.length && quiet < silence; i++) {
      if (left[i] === 0 && right[i] === 0) quiet++;
      else {
        quiet = 0;
        end = i + 1;
      }
    }
    const want = window.heroAudioReference(results.length);
    let first = 0;
    while (first < want.length / 2 && want[2 * first] === 0 && want[2 * first + 1] === 0) first++;
    let last = want.length / 2;
    while (last > first && want[2 * last - 2] === 0 && want[2 * last - 1] === 0) last--;
    // Chromium starts a source on the block it finds at hand and sometimes on a neighboring sample, so the cue may
    // begin a few frames early or late. A cue is compared at the offset, within a few frames, where it matches best.
    // A mixed-up sample, gain, or pan still differs at every offset.
    const reach = 4;
    const frames = last - first;
    let best = null;
    for (let lag = -reach; lag <= reach; lag++) {
      let worst = 0, where = -1, seen = "";
      for (let i = -reach; i < frames + reach; i++) {
        const have = [left[at + lag + i] ?? 0, right[at + lag + i] ?? 0].map(sample => Math.max(-1, Math.min(1, sample)));
        const ref = i >= 0 && i < frames ? [want[2 * (first + i)], want[2 * (first + i) + 1]] : [0, 0];
        const diff = Math.max(Math.abs(have[0] - ref[0]), Math.abs(have[1] - ref[1]));
        if (diff > worst) [worst, where, seen] = [diff, i, `rendered ${have.join(", ")} where the mixer has ${ref.join(", ")}`];
      }
      if (!best || worst < best.worst) best = { worst, where, seen, lag };
    }
    const { worst, where, seen, lag } = best;
    results.push({ frames: end - at, expected: frames, worst, at: where, seen, lag, limit });
    at = end;
  }
  return results;
}

const [directory, ...extra] = process.argv.slice(2);
if (!directory || extra.length) throw new Error("Usage: node scripts/smoke-hero-audio.mjs AUTOPILOT_WEB_DIRECTORY");
const server = await serveAssets(0, directory, routes);
try {
  const browser = await launch();
  try {
    if (!isChromium(browser)) {
      // Only Chromium lets a page tap its own graph this way: Firefox and WebKit did not run it.
      skip(browser, "Hero audio samples", "the software tap needs AudioWorklet on a context with a forced sample rate");
    } else {
      const page = await browser.newPage({ viewport: { width: 800, height: 450 } });
      page.setDefaultTimeout(10_000);
      try {
        await page.addInitScript(tapAudio, 48_000);
        await page.goto(`http://127.0.0.1:${server.address().port}/?audio`);
        await page.waitForFunction(() => window.heroAudioSegments);
        const canvas = page.locator("#goje");
        await canvas.focus();
        // The first trusted key press unlocks audio and so creates the context; the script starts on the Space after it,
        // once the tap's worklet has loaded, so that no cue's first samples are missed.
        await canvas.press("r");
        await page.waitForFunction(() => window.heroAudioTap.recorder !== null);
        await canvas.press("Space");
        await page.waitForFunction(() => window.heroAudioDone === true, undefined, { timeout: 60_000 });
        // The script ends a half second after its last cue; wait for the tap to show that silence.
        await page.waitForFunction(() => {
          const { left } = window.heroAudioTap;
          return left.slice(-100).every(chunk => chunk.every(sample => sample === 0));
        });
        const segments = await page.evaluate(compareSegments, { limit: tolerance, silence: silentFrames });
        const expected = await page.evaluate(() => window.heroAudioSegments);
        const starts = await page.evaluate(() => window.heroAudioTap.starts);
        assert.equal(segments.length, expected, `the page rendered ${segments.length} segments, want ${expected}`);
        assert.equal(starts, 1 + 1 + 1 + 1 + 1 + 1 + 1 + 1 + 3 + 1, "one source for each cue request of the script");
        for (const [i, segment] of segments.entries()) {
          // The comparison covers four frames on each side of the cue, so a cue that runs on or stops short fails there.
          assert.ok(Math.abs(segment.frames - segment.expected) <= 8, `segment ${i} lasts ${segment.frames} frames, want ${segment.expected}`);
          assert.ok(segment.worst <= tolerance, `segment ${i} differs from the mixer by ${segment.worst} at frame ${segment.at}: ${segment.seen}`);
        }
        const worst = Math.max(...segments.map(segment => segment.worst));
        console.log(`passed (${label(browser)}): Hero's ${segments.length} audio segments (every cue, a chord, and a panned cue; ` +
          `${segments.reduce((sum, segment) => sum + segment.frames, 0)} frames of both channels) match the Go mixer ` +
          `within ${tolerance.toExponential(2)}; the worst sample differs by ${worst.toExponential(2)}`);
      } finally {
        await page.close();
      }
    }
  } finally {
    await browser.close();
  }
} finally {
  await promisify(server.close.bind(server))();
}
