/** @file Bind browser input, drawing, and PNG handoff to the Go Pixel Art Maker document. */

/**
 * Find a static element in the Pixel Art Maker page.
 * @template {Element} T
 * @param {string} id - Element ID.
 * @returns {T} The corresponding element.
 */
function element(id) {
  return /** @type {T} */ (document.getElementById(id));
}

const editors = ["project", "tools", "palette-panel", "layer-panel", "timeline"].map(id => /** @type {HTMLFieldSetElement} */ (element(id)));
const allControls = [...editors, /** @type {HTMLFieldSetElement} */ (element("view"))];
const widthInput = /** @type {HTMLInputElement} */ (element("width"));
const heightInput = /** @type {HTMLInputElement} */ (element("height"));
const nameInput = /** @type {HTMLInputElement} */ (element("name"));
const newButton = /** @type {HTMLButtonElement} */ (element("new"));
const openButton = /** @type {HTMLButtonElement} */ (element("open"));
const fileInput = /** @type {HTMLInputElement} */ (element("file"));
const saveButton = /** @type {HTMLButtonElement} */ (element("save"));
const exportButton = /** @type {HTMLButtonElement} */ (element("export"));
const undo = /** @type {HTMLButtonElement} */ (element("undo"));
const redo = /** @type {HTMLButtonElement} */ (element("redo"));
const pencil = element("pencil");
const eraser = element("eraser");
const color = /** @type {HTMLInputElement} */ (element("color"));
const zoomSelect = /** @type {HTMLSelectElement} */ (element("zoom"));
const onionSelect = /** @type {HTMLSelectElement} */ (element("onion"));
const playButton = element("play");
const playhead = element("playhead");
const swatchList = element("palette");
const paletteFile = /** @type {HTMLInputElement} */ (element("palette-file"));
const layerList = element("layers");
const layerName = /** @type {HTMLInputElement} */ (element("layer-name"));
const clipList = element("clips");
const clipName = /** @type {HTMLInputElement} */ (element("clip-name"));
const frameList = element("frames");
const ticksInput = /** @type {HTMLInputElement} */ (element("ticks"));
const pivotX = /** @type {HTMLInputElement} */ (element("pivot-x"));
const pivotY = /** @type {HTMLInputElement} */ (element("pivot-y"));
const status = element("status");
const coordinate = element("coordinate");
const dirtyOutput = element("dirty");
const grid = /** @type {HTMLElement} */ (element("grid"));
const lines = /** @type {HTMLElement} */ (element("lines"));
const cursor = /** @type {HTMLElement} */ (element("cursor"));
const art = /** @type {HTMLCanvasElement} */ (element("art"));
const nativeCanvas = /** @type {HTMLCanvasElement} */ (element("native"));
const preview = /** @type {HTMLElement} */ (element("preview"));
const artContext = art.getContext("2d");
const nativeContext = nativeCanvas.getContext("2d");
// Onion neighbors and the active frame are drawn through this canvas so they can be layered.
const scratch = document.createElement("canvas");
const scratchContext = scratch.getContext("2d");

/**
 * Load Wasm and connect the page to its single document.
 * @returns {Promise<void>} Resolves when projects can be created or opened.
 */
async function start() {
  if (!artContext || !nativeContext || !scratchContext) throw new Error("Canvas is unavailable.");
  const go = new Go();
  const response = await fetch("pixelart.wasm");
  if (!response.ok) throw new Error(`Wasm download failed: HTTP ${response.status}`);
  const { instance } = await WebAssembly.instantiateStreaming(response, go.importObject);
  go.run(instance).then(() => stop("The Pixel Art Maker core stopped. Reload the page."), error => stop(error.message));
  const core = globalThis.gojePixelArt;
  if (!core) throw new Error("The Pixel Art Maker core did not start.");
  const { maxAxis, maxPNGBytes, maxProjectBytes, maxTicks } = core;
  widthInput.max = heightInput.max = String(maxAxis);
  ticksInput.max = String(maxTicks);
  let width = 0;
  let height = 0;
  /** @type {ImageData | null} */
  let frame = null;
  /** @type {ImageData | null} */
  let ghost = null;
  /** The last state read from Go. */
  let state = core.state();
  let x = 0;
  let y = 0;
  let dirty = false;
  let erasing = false;
  /** The selected palette swatch, or -1; the color input is separate so a swatch can be recolored. */
  let swatch = -1;
  /** @type {number | null} */
  let pointer = null;
  // Bumped by every document action so an older file read cannot replace newer work.
  let revision = 0;
  let pendingFrame = 0;
  // Playback only draws the 1× preview; the document is untouched.
  /** @type {{frame: number, elapsed: number, last: number, id: number} | null} */
  let playing = null;
  let shown = "";

  /** @returns {string} The download name stem, without characters browsers reject. */
  function stem() {
    return nameInput.value.trim().replace(/[\\/:*?"<>|\x00-\x1f]/g, "-") || "sprite";
  }

  /** Copy the Go pixels into both canvases once and refresh document controls. */
  function render() {
    if (pendingFrame) cancelAnimationFrame(pendingFrame);
    pendingFrame = 0;
    state = core.state();
    dirty = state.dirty;
    dirtyOutput.textContent = width === 0 ? "No project open" : dirty ? "Unsaved changes" : "Saved";
    undo.disabled = !state.canUndo;
    redo.disabled = !state.canRedo;
    newButton.disabled = openButton.disabled = pointer !== null;
    saveButton.disabled = exportButton.disabled = pointer !== null || width === 0;
    if (!frame || !ghost) return;
    panels();
    const error = core.composite(state.activeClip, state.activeFrame, frame.data);
    if (error) {
      message(error, true);
      return;
    }
    drawView();
    if (!playing) nativeContext.putImageData(frame, 0, 0);
  }

  /** Draw the active frame, with any onion skin neighbors behind it, in the view only. */
  function drawView() {
    const onion = Number(onionSelect.value) > 0 ? core.onion(Number(onionSelect.value)) : [];
    if (onion.length === 0) {
      artContext.putImageData(frame, 0, 0);
      return;
    }
    artContext.clearRect(0, 0, width, height);
    // Farthest first, so nearer neighbors and the frame itself draw over them.
    for (const { clip, frame: index, offset } of [...onion].sort((a, b) => Math.abs(b.offset) - Math.abs(a.offset))) {
      if (core.composite(clip, index, ghost.data)) continue;
      const data = ghost.data;
      for (let i = 0; i < data.length; i += 4) {
        data[i] = offset < 0 ? 255 : 0;
        data[i + 1] = offset < 0 ? 0 : 255;
        data[i + 2] = 0;
        data[i + 3] = Math.round(data[i + 3] * 0.25 / Math.abs(offset));
      }
      scratchContext.putImageData(ghost, 0, 0);
      artContext.drawImage(scratch, 0, 0);
    }
    scratchContext.putImageData(frame, 0, 0);
    artContext.drawImage(scratch, 0, 0);
  }

  /** Coalesce pointer-driven redraws into at most one per display frame. */
  function scheduleRender() {
    pendingFrame ||= requestAnimationFrame(render);
  }

  /**
   * Make a button for a list item.
   * @param {string} id - Stable element ID, so focus survives a rebuild.
   * @param {string} text - Visible label.
   * @param {number} index - Item index kept for the delegated click handler.
   * @param {boolean} [pressed] - Whether the item is the selected one.
   * @returns {HTMLButtonElement} The new button.
   */
  function itemButton(id, text, index, pressed) {
    const button = document.createElement("button");
    button.type = "button";
    button.id = id;
    button.textContent = text;
    button.dataset.index = String(index);
    if (pressed !== undefined) button.setAttribute("aria-pressed", String(pressed));
    return button;
  }

  /** Rebuild the layer, timeline, and palette lists when what they show has changed. */
  function panels() {
    const { activeClip: c, activeFrame: f, activeLayer: l, layers, clips, palette } = state;
    const key = JSON.stringify([c, f, l, layers, clips, palette, swatch, state.pivotX, state.pivotY]);
    if (key === shown) return;
    shown = key;
    const focused = document.activeElement?.id;
    layerList.replaceChildren(...layers.map((/** @type {{name: string, visible: boolean}} */ layer, /** @type {number} */ i) => {
      const item = document.createElement("li");
      const visible = document.createElement("input");
      visible.type = "checkbox";
      visible.id = `layer-visible-${i}`;
      visible.checked = layer.visible;
      visible.dataset.index = String(i);
      visible.setAttribute("aria-label", `Visible: ${layer.name}`);
      item.append(itemButton(`layer-${i}`, layer.name, i, i === l), visible);
      return item;
    }).reverse());
    clipList.replaceChildren(...clips.map((/** @type {{name: string}} */ clip, /** @type {number} */ i) => {
      const item = document.createElement("li");
      item.append(itemButton(`clip-${i}`, clip.name, i, i === c));
      return item;
    }));
    frameList.replaceChildren(...clips[c].ticks.map((/** @type {number} */ ticks, /** @type {number} */ i) => {
      const item = document.createElement("li");
      item.append(itemButton(`frame-${i}`, `Frame ${i + 1} (${ticks} ticks)`, i, i === f));
      return item;
    }));
    swatchList.replaceChildren(...palette.map((/** @type {string} */ hex, /** @type {number} */ i) => {
      const button = itemButton(`swatch-${i}`, "", i, i === swatch);
      button.setAttribute("aria-label", hex);
      button.title = hex;
      button.style.setProperty("--swatch", hex);
      return button;
    }));
    if (document.activeElement !== layerName) layerName.value = layers[l].name;
    if (document.activeElement !== clipName) clipName.value = clips[c].name;
    if (document.activeElement !== ticksInput) ticksInput.value = String(clips[c].ticks[f]);
    if (document.activeElement !== pivotX) pivotX.value = String(state.pivotX);
    if (document.activeElement !== pivotY) pivotY.value = String(state.pivotY);
    if (focused) document.getElementById(focused)?.focus();
  }

  /**
   * Report the result of a Go edit and redraw after a success.
   * @param {string} error - The empty string on success, or the diagnostic.
   * @param {string} [text] - Status to show after a success.
   * @returns {boolean} Whether the edit succeeded.
   */
  function act(error, text) {
    if (error) {
      message(error, true);
      return false;
    }
    revision++;
    render();
    // A success clears a stale error.
    message(text ?? "");
    return true;
  }

  /** Resize the view for the document that finishOpen just made live. */
  function load() {
    stopPlayback();
    swatch = -1;
    shown = "";
    state = core.state();
    ({ width, height } = state);
    widthInput.value = String(width);
    heightInput.value = String(height);
    pivotX.max = String(width);
    pivotY.max = String(height);
    art.width = nativeCanvas.width = scratch.width = width;
    art.height = nativeCanvas.height = scratch.height = height;
    frame = new ImageData(width, height);
    ghost = new ImageData(width, height);
    const longest = Math.max(width, height);
    // Pick the largest zoom that keeps the sprite within a comfortable on-screen size.
    zoomSelect.value = [...zoomSelect.options].map(o => o.value).filter(z => longest * Number(z) <= 640).pop() ?? "1";
    grid.hidden = preview.hidden = false;
    grid.tabIndex = 0;
    layout();
    move(0, 0);
    render();
  }

  /** Apply the CSS zoom; the canvas keeps native backing pixels. */
  function layout() {
    const zoom = Number(zoomSelect.value);
    grid.style.setProperty("--z", String(zoom));
    grid.style.width = `${width * zoom}px`;
    grid.style.height = `${height * zoom}px`;
    lines.hidden = zoom < 4;
    move(x, y);
  }

  /**
   * Set the active pixel and the visible coordinate.
   * @param {number} column - In-bounds pixel column.
   * @param {number} row - In-bounds pixel row.
   */
  function move(column, row) {
    x = column;
    y = row;
    const zoom = Number(zoomSelect.value);
    cursor.style.transform = `translate(${x * zoom}px, ${y * zoom}px)`;
    coordinate.textContent = `(${x}, ${y})`;
  }

  /**
   * Project a pointer onto the grid, including coordinates beyond its edges.
   * @param {PointerEvent} event - Pointer sample, which may be captured outside the grid.
   * @returns {[number, number]} Pixel column and row.
   */
  function pixelAt(event) {
    const rect = grid.getBoundingClientRect();
    return [Math.floor((event.clientX - rect.left) * width / rect.width), Math.floor((event.clientY - rect.top) * height / rect.height)];
  }

  /** @returns {number} The RGB pencil color, or -1 for the eraser. */
  function ink() {
    return erasing ? -1 : Number.parseInt(color.value.slice(1), 16);
  }

  /**
   * Apply a pointer sample; Go breaks interpolation when it falls outside the grid.
   * @param {PointerEvent} event - Active pointer sample.
   */
  function extend(event) {
    const [column, row] = pixelAt(event);
    core.extend(column, row);
    if (column >= 0 && column < width && row >= 0 && row < height) move(column, row);
  }

  /**
   * Settle the active stroke before releasing capture, which itself dispatches an event.
   * @param {boolean} commit - Whether to keep the stroke.
   */
  function finish(commit) {
    if (pointer === null) return;
    const id = pointer;
    pointer = null;
    core.end(commit);
    if (grid.hasPointerCapture(id)) grid.releasePointerCapture(id);
    render();
    if (!commit) message("Canceled the stroke.");
  }

  /**
   * Ask before a staged candidate replaces unsaved work, then swap or discard it.
   * @param {string} prompt - Confirmation shown when the current project has unsaved changes.
   * @returns {boolean} Whether the candidate became the live document.
   */
  function replace(prompt) {
    const accepted = !dirty || window.confirm(prompt);
    core.finishOpen(accepted);
    if (accepted) load();
    else message("Kept the current project.");
    return accepted;
  }

  /**
   * Read a user-selected file within a size limit.
   * @param {File} file - File explicitly selected by the user.
   * @param {number} limit - Largest accepted size in bytes.
   * @returns {Promise<Uint8Array | null>} The bytes, or null after reporting why not (or if superseded).
   */
  async function read(file, limit) {
    const ticket = ++revision;
    if (file.size > limit) {
      message(`${file.name} exceeds ${limit} bytes.`, true);
      return null;
    }
    let buffer;
    try {
      buffer = await file.arrayBuffer();
    } catch {
      if (ticket === revision) message(`Could not read ${file.name}.`, true);
      return null;
    }
    // A newer selection or document action wins, regardless of file read order.
    return ticket === revision ? new Uint8Array(buffer) : null;
  }

  /**
   * Validate a chosen PNG or project file before asking to discard edits.
   * @param {File} file - File explicitly selected by the user.
   * @returns {Promise<void>} Resolves after the candidate is handled or superseded.
   */
  async function openFile(file) {
    const project = /\.json$/i.test(file.name);
    if (!project && !/\.png$/i.test(file.name)) {
      message(`${file.name}: choose a .png or a .json project file.`, true);
      return;
    }
    const bytes = await read(file, project ? maxProjectBytes : maxPNGBytes);
    if (!bytes) return;
    const error = project ? core.stageOpenProject(bytes) : core.stageOpenPNG(bytes);
    if (error) {
      message(`${file.name}: ${error}`, true);
      return;
    }
    if (replace(`Discard unsaved changes and open ${file.name}?`)) {
      nameInput.value = file.name.replace(/(\.goje-art)?\.(json|png)$/i, "") || "sprite";
      message(`Opened ${file.name}.`);
    }
  }

  /**
   * Hand bytes to the browser as a download.
   * @param {Uint8Array} bytes - File contents.
   * @param {string} name - Suggested file name.
   * @param {string} type - Media type.
   */
  function download(bytes, name, type) {
    const url = URL.createObjectURL(new Blob([bytes], { type }));
    const link = document.createElement("a");
    link.href = url;
    link.download = name;
    link.click();
    // Let the browser consume the URL before releasing the blob.
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }

  /** Stop playback and give the editing controls back. */
  function stopPlayback() {
    if (!playing) return;
    cancelAnimationFrame(playing.id);
    playing = null;
    for (const fieldset of editors) fieldset.disabled = false;
    playButton.textContent = "Play";
    playhead.textContent = "";
    render();
  }

  /** Play the active clip from the active frame, at 60 ticks a second, in the 1× preview only. */
  function startPlayback() {
    if (width === 0 || pointer !== null) return;
    const { activeClip: clip, activeFrame: first } = state;
    const ticks = /** @type {number[]} */ (state.clips[clip].ticks);
    const total = ticks.reduce((a, b) => a + b, 0);
    const show = (/** @type {number} */ index) => {
      if (core.composite(clip, index, frame.data)) return;
      nativeContext.putImageData(frame, 0, 0);
      playhead.textContent = `Frame ${index + 1} of ${ticks.length}`;
    };
    playing = { frame: first, elapsed: 0, last: performance.now(), id: 0 };
    for (const fieldset of editors) fieldset.disabled = true;
    playButton.textContent = "Stop";
    show(first);
    const step = (/** @type {number} */ now) => {
      if (!playing) return;
      // Whole loops are skipped so a long pause cannot spin here.
      playing.elapsed = (playing.elapsed + (now - playing.last) * 60 / 1000) % total;
      playing.last = now;
      let index = playing.frame;
      while (playing.elapsed >= ticks[index]) {
        playing.elapsed -= ticks[index];
        index = (index + 1) % ticks.length;
      }
      if (index !== playing.frame) show(playing.frame = index);
      playing.id = requestAnimationFrame(step);
    };
    playing.id = requestAnimationFrame(step);
  }

  grid.addEventListener("pointerdown", event => {
    if (pointer !== null || playing || event.button !== 0 || width === 0) return;
    const [column, row] = pixelAt(event);
    if (!core.begin(column, row, ink())) return;
    event.preventDefault();
    revision++;
    pointer = event.pointerId;
    grid.focus({ preventScroll: true });
    grid.setPointerCapture(pointer);
    move(column, row);
    render();
  });
  grid.addEventListener("pointermove", event => {
    if (event.pointerId !== pointer) return;
    // Process coalesced samples so a short excursion outside the grid still breaks the stroke.
    for (const sample of event.getCoalescedEvents?.() ?? []) extend(sample);
    extend(event);
    scheduleRender();
  });
  grid.addEventListener("pointerup", event => {
    if (event.pointerId !== pointer) return;
    extend(event);
    finish(true);
  });
  for (const name of ["pointercancel", "lostpointercapture"]) {
    grid.addEventListener(name, event => {
      if (event.pointerId === pointer) finish(false);
    });
  }
  grid.addEventListener("blur", () => finish(false));
  grid.addEventListener("keydown", event => {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    switch (event.key) {
      case "ArrowLeft": move(Math.max(0, x - 1), y); break;
      case "ArrowRight": move(Math.min(width - 1, x + 1), y); break;
      case "ArrowUp": move(x, Math.max(0, y - 1)); break;
      case "ArrowDown": move(x, Math.min(height - 1, y + 1)); break;
      case "Escape": finish(false); break;
      case "Enter":
      case " ":
        if (pointer === null && !playing && !event.repeat && core.begin(x, y, ink())) {
          revision++;
          core.end(true);
          render();
        }
        break;
      default: return;
    }
    event.preventDefault();
    if (event.key.startsWith("Arrow")) cursor.scrollIntoView({ block: "nearest", inline: "nearest" });
  });

  pencil.addEventListener("click", () => selectTool(false));
  eraser.addEventListener("click", () => selectTool(true));
  color.addEventListener("input", () => selectTool(false));
  zoomSelect.addEventListener("change", () => {
    layout();
    cursor.scrollIntoView({ block: "nearest", inline: "nearest" });
  });
  onionSelect.addEventListener("change", render);
  playButton.addEventListener("click", () => (playing ? stopPlayback() : startPlayback()));
  undo.addEventListener("click", () => { if (core.undo()) { revision++; render(); } });
  redo.addEventListener("click", () => { if (core.redo()) { revision++; render(); } });
  newButton.addEventListener("click", () => {
    revision++;
    const w = widthInput.valueAsNumber;
    const h = heightInput.valueAsNumber;
    if (!Number.isInteger(w) || w < 1 || w > maxAxis || !Number.isInteger(h) || h < 1 || h > maxAxis) {
      message(`Width and height must be whole numbers from 1 to ${maxAxis}.`, true);
      return;
    }
    const error = core.stageNew(w, h);
    if (error) {
      message(error, true);
      return;
    }
    if (replace(`Discard unsaved changes and create a blank ${w} × ${h} project?`)) {
      nameInput.value = "sprite";
      message(`Created a blank ${w} × ${h} project.`);
    }
  });
  openButton.addEventListener("click", () => { revision++; fileInput.click(); });
  fileInput.addEventListener("change", () => {
    const file = fileInput.files?.[0];
    fileInput.value = "";
    if (file) void openFile(file);
  });
  saveButton.addEventListener("click", () => {
    const bytes = core.marshalProject();
    if (typeof bytes === "string") {
      message(bytes, true);
      return;
    }
    const name = `${stem()}.goje-art.json`;
    download(bytes, name, "application/json");
    core.markSaved();
    render();
    message(`${name} handed off to the browser for download.`);
  });
  exportButton.addEventListener("click", () => {
    const sheet = core.exportSheet();
    if (typeof sheet === "string") {
      message(sheet, true);
      return;
    }
    // Exporting a game asset does not save the project, so the dirty state stays as it was.
    const name = stem();
    download(sheet.png, `${name}.png`, "image/png");
    download(sheet.json, `${name}.json`, "application/json");
    message(`${name}.png and ${name}.json handed off to the browser for download.`);
  });
  window.addEventListener("beforeunload", event => {
    if (!dirty) return;
    event.preventDefault();
    event.returnValue = "";
  });

  // Layers are listed top first, but every index sent to Go is the bottom-to-top index.
  layerList.addEventListener("click", event => {
    const button = /** @type {HTMLElement} */ (event.target).closest("button");
    if (button) act(core.setActive(state.activeClip, state.activeFrame, Number(button.dataset.index)));
  });
  layerList.addEventListener("change", event => {
    const box = /** @type {HTMLInputElement} */ (event.target);
    act(core.setLayerVisible(Number(box.dataset.index), box.checked));
  });
  element("add-layer").addEventListener("click", () =>
    act(core.addLayer(layerName.value.trim() || `layer ${state.layers.length + 1}`)));
  element("rename-layer").addEventListener("click", () => act(core.renameLayer(state.activeLayer, layerName.value.trim())));
  element("layer-up").addEventListener("click", () => act(core.moveLayer(state.activeLayer, state.activeLayer + 1)));
  element("layer-down").addEventListener("click", () => act(core.moveLayer(state.activeLayer, state.activeLayer - 1)));
  element("remove-layer").addEventListener("click", () => act(core.removeLayer(state.activeLayer)));

  clipList.addEventListener("click", event => {
    const button = /** @type {HTMLElement} */ (event.target).closest("button");
    if (button) act(core.setActive(Number(button.dataset.index), 0, state.activeLayer));
  });
  element("add-clip").addEventListener("click", () => act(core.addClip(clipName.value.trim() || `clip${state.clips.length + 1}`)));
  element("rename-clip").addEventListener("click", () => act(core.renameClip(state.activeClip, clipName.value.trim())));
  element("clip-up").addEventListener("click", () => act(core.moveClip(state.activeClip, state.activeClip - 1)));
  element("clip-down").addEventListener("click", () => act(core.moveClip(state.activeClip, state.activeClip + 1)));
  element("remove-clip").addEventListener("click", () => act(core.removeClip(state.activeClip)));
  frameList.addEventListener("click", event => {
    const button = /** @type {HTMLElement} */ (event.target).closest("button");
    if (button) act(core.setActive(state.activeClip, Number(button.dataset.index), state.activeLayer));
  });
  element("add-frame").addEventListener("click", () => act(core.addFrame(state.activeClip)));
  element("copy-frame").addEventListener("click", () => act(core.copyFrame(state.activeClip, state.activeFrame)));
  element("remove-frame").addEventListener("click", () => act(core.removeFrame(state.activeClip, state.activeFrame)));
  element("frame-left").addEventListener("click", () =>
    act(core.moveFrame(state.activeClip, state.activeFrame, state.activeFrame - 1)));
  element("frame-right").addEventListener("click", () =>
    act(core.moveFrame(state.activeClip, state.activeFrame, state.activeFrame + 1)));
  /** Put the document's values back into inputs whose edit was refused. */
  const restore = () => {
    ticksInput.value = String(state.clips[state.activeClip].ticks[state.activeFrame]);
    pivotX.value = String(state.pivotX);
    pivotY.value = String(state.pivotY);
  };
  ticksInput.addEventListener("change", () => {
    if (!act(core.setTicks(state.activeClip, state.activeFrame, ticksInput.valueAsNumber))) restore();
  });
  for (const input of [pivotX, pivotY]) {
    input.addEventListener("change", () => {
      if (!act(core.setPivot(pivotX.valueAsNumber, pivotY.valueAsNumber))) restore();
    });
  }

  swatchList.addEventListener("click", event => {
    const button = /** @type {HTMLElement} */ (event.target).closest("button");
    if (!button) return;
    swatch = Number(button.dataset.index);
    color.value = /** @type {string} */ (button.getAttribute("aria-label"));
    selectTool(false);
    shown = "";
    render();
  });
  /** @returns {number} The color input as packed RGB. */
  const picked = () => Number.parseInt(color.value.slice(1), 16);
  /**
   * Run a palette edit on the selected swatch.
   * @param {(index: number) => string} edit - Go edit given the swatch index.
   * @param {string} text - Status after a success.
   * @param {boolean} [remove] - Whether the edit removes the swatch, which clears the selection.
   */
  const onSwatch = (edit, text, remove = false) => {
    if (swatch < 0) {
      message("Select a swatch first.", true);
      return;
    }
    const index = swatch;
    if (remove) swatch = -1;
    if (!act(edit(index), text) && remove) swatch = index;
  };
  element("add-swatch").addEventListener("click", () => act(core.addSwatch(picked()), `Added ${color.value}.`));
  element("replace-swatch").addEventListener("click", () => onSwatch(i => core.setSwatch(i, picked()), `Changed the swatch to ${color.value}.`));
  element("remove-swatch").addEventListener("click", () => onSwatch(i => core.removeSwatch(i), "Removed the swatch.", true));
  element("fill-artwork").addEventListener("click", () => {
    swatch = -1;
    act(core.fillPaletteFromArtwork(), "Filled the palette from the artwork.");
  });
  element("fill-png").addEventListener("click", () => { revision++; paletteFile.click(); });
  paletteFile.addEventListener("change", async () => {
    const file = paletteFile.files?.[0];
    paletteFile.value = "";
    if (!file) return;
    const bytes = await read(file, maxPNGBytes);
    if (!bytes) return;
    swatch = -1;
    if (act(core.fillPaletteFromPNG(bytes), `Filled the palette from ${file.name}.`)) return;
    message(`${file.name}: ${status.textContent}`, true);
  });
  element("download-palette").addEventListener("click", () => {
    const bytes = core.exportPalettePNG();
    if (typeof bytes === "string") {
      message(bytes, true);
      return;
    }
    download(bytes, `${stem()}-palette.png`, "image/png");
    message(`${stem()}-palette.png handed off to the browser for download.`);
  });

  /** @param {boolean} erase - Whether the next gesture will erase pixels. */
  function selectTool(erase) {
    erasing = erase;
    pencil.setAttribute("aria-pressed", String(!erase));
    eraser.setAttribute("aria-pressed", String(erase));
  }

  render();
  for (const fieldset of allControls) fieldset.disabled = false;
  message("Ready. Create a project or open a PNG or project file.");
}

/**
 * Show a message without treating filenames or decoder diagnostics as markup.
 * @param {string} text - Visible diagnostic or status.
 * @param {boolean} [error] - Whether the message reports a failure.
 */
function message(text, error = false) {
  status.textContent = text;
  status.toggleAttribute("data-error", error);
}

/** @param {string} text - Diagnostic describing why editing stopped. */
function stop(text) {
  for (const fieldset of allControls) fieldset.disabled = true;
  grid.removeAttribute("tabindex");
  message(text, true);
}

start().catch(error => stop(error.message));
