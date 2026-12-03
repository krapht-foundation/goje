/** @file Bind browser input and PNG handoff to the Go Tile Maker document. */

/**
 * Find a static element in the Tile Maker page.
 * @template {Element} T
 * @param {string} id - Element ID.
 * @returns {T} The corresponding element.
 */
function element(id) {
  return /** @type {T} */ (document.getElementById(id));
}

const grid = /** @type {HTMLElement} */ (element("grid"));
const fileInput = /** @type {HTMLInputElement} */ (element("file"));
const color = /** @type {HTMLInputElement} */ (element("color"));
const guideToggle = /** @type {HTMLInputElement} */ (element("guide-toggle"));
const undo = /** @type {HTMLButtonElement} */ (element("undo"));
const redo = /** @type {HTMLButtonElement} */ (element("redo"));
const exportButton = /** @type {HTMLButtonElement} */ (element("export"));
const newButton = /** @type {HTMLButtonElement} */ (element("new"));
const openButton = /** @type {HTMLButtonElement} */ (element("open"));
const pencil = element("pencil");
const eraser = element("eraser");
const status = element("status");
const controls = /** @type {HTMLFieldSetElement} */ (element("controls"));
const cursor = /** @type {HTMLElement} */ (element("cursor"));
const tile = /** @type {HTMLCanvasElement} */ (element("tile"));
const editContext = tile.getContext("2d");
const nativeContext = /** @type {HTMLCanvasElement} */ (element("native")).getContext("2d");
const modeTile = element("mode-tile");
const modeSet = element("mode-set");
const setControls = /** @type {HTMLFieldSetElement} */ (element("set-controls"));
const variants = element("variants");
const edgeColor = /** @type {HTMLInputElement} */ (element("edge-color"));
const generateButton = /** @type {HTMLButtonElement} */ (element("generate"));
const downloadSet = /** @type {HTMLButtonElement} */ (element("download-set"));
const mapFigure = element("map-figure");
const map = element("map");
const mapCursor = element("map-cursor");
const mapContext = /** @type {HTMLCanvasElement} */ (element("map-canvas")).getContext("2d");
const repeatContext = /** @type {HTMLCanvasElement} */ (element("repeat")).getContext("2d");

/**
 * Load Wasm and connect the page to its single document.
 * @returns {Promise<void>} Resolves when editing is enabled.
 */
async function start() {
  if (!editContext || !nativeContext || !repeatContext || !mapContext) throw new Error("Canvas is unavailable.");
  const go = new Go();
  const response = await fetch("tilemaker.wasm");
  if (!response.ok) throw new Error(`Wasm download failed: HTTP ${response.status}`);
  const { instance } = await WebAssembly.instantiateStreaming(response, go.importObject);
  go.run(instance).then(() => stop("The Tile Maker core stopped. Reload the page."), error => stop(error.message));
  const core = globalThis.gojeTileMaker;
  if (!core) throw new Error("The Tile Maker core did not start.");
  const { width, height, maxBytes, previewWidth, previewHeight, previewCells } = core;
  const frame = editContext.createImageData(width, height);
  const mapFrame = mapContext.createImageData(previewWidth, previewHeight);
  const neighbors = ["north", "east", "south", "west"];
  const variantButtons = [];
  let setMode = false;
  let cellX = 0;
  let cellY = 0;
  const halfWidth = width / 2;
  const halfHeight = height / 2;
  let x = 0;
  let y = 0;
  let dirty = false;
  let erasing = false;
  /** @type {number | null} */
  let pointer = null;
  let revision = 0;

  /** Draw the current pixels; grid lines, cursor, and guide are separate DOM overlays. */
  function render() {
    const state = core.snapshot(frame.data);
    dirty = state.dirty;
    element("dirty").textContent = dirty ? "Unsaved changes" : "Saved";
    undo.disabled = !state.canUndo;
    redo.disabled = !state.canRedo;
    newButton.disabled = openButton.disabled = exportButton.disabled = pointer !== null;
    generateButton.disabled = downloadSet.disabled = pointer !== null;
    editContext.putImageData(frame, 0, 0);
    nativeContext.putImageData(frame, 0, 0);
    repeatContext.clearRect(0, 0, 2 * width, 2 * height);
    // Match the courtyard axes: +x goes down-right, +y down-left. Draw back to front.
    repeatContext.drawImage(tile, halfWidth, 0);
    repeatContext.drawImage(tile, width, halfHeight);
    repeatContext.drawImage(tile, 0, halfHeight);
    repeatContext.drawImage(tile, halfWidth, height);
    if (setMode) {
      core.renderPreview(mapFrame.data);
      mapContext.putImageData(mapFrame, 0, 0);
    }
  }

  /**
   * Show which neighbors each tile of the set stands for.
   * @param {number} mask - Tile number, the sum of 1 north, 2 east, 4 south, and 8 west.
   * @returns {string} Neighbor names, or "no neighbors".
   */
  function describe(mask) {
    const names = neighbors.filter((_, bit) => mask & (1 << bit));
    return names.length ? names.join(", ") : "no neighbors";
  }

  for (let mask = 0; mask < 16; mask++) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = `${mask}: ${describe(mask)}`;
    button.setAttribute("aria-label", `Variant ${mask}, ground to ${describe(mask)}`);
    button.setAttribute("aria-pressed", String(mask === 0));
    button.addEventListener("click", () => {
      if (!core.selectVariant(mask)) return;
      revision++;
      showVariant(mask);
      render();
      message(`Editing variant ${mask}, ground to ${describe(mask)}.`);
    });
    variantButtons.push(button);
    variants.append(button);
  }

  /** @param {number} mask - The active variant, which is also the pressed button. */
  function showVariant(mask) {
    variantButtons.forEach((other, index) => other.setAttribute("aria-pressed", String(index === mask)));
  }

  /**
   * Show the preview cell under the keyboard cursor.
   * @param {number} column - Preview column.
   * @param {number} row - Preview row.
   */
  function moveCell(column, row) {
    cellX = column;
    cellY = row;
    mapCursor.style.transform = `translate(${50 * (column - row + previewCells - 1)}%, ${50 * (column + row)}%)`;
    element("map-cell").textContent = `Cell (${column}, ${row}): ${core.ground(column, row) ? "ground" : "not ground"}`;
  }

  /**
   * Toggle a preview cell and redraw the map.
   * @param {number} column - Preview column.
   * @param {number} row - Preview row.
   */
  function toggleCell(column, row) {
    if (!core.toggleCell(column, row)) return;
    render();
    moveCell(column, row);
  }

  /**
   * Set the keyboard cursor and the visible active coordinate.
   * @param {number} column - In-bounds pixel column.
   * @param {number} row - In-bounds pixel row.
   */
  function move(column, row) {
    x = column;
    y = row;
    cursor.style.transform = `translate(${100 * x}%, ${100 * y}%)`;
    element("coordinate").textContent = `(${x}, ${y})`;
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
   * Apply a pointer sample, breaking interpolation when it falls outside the grid.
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
  }

  /**
   * Validate a chosen file before asking to discard edits.
   * @param {File} file - File explicitly selected by the user.
   * @returns {Promise<void>} Resolves after the candidate is handled or superseded.
   */
  async function openPNG(file) {
    const ticket = ++revision;
    if (file.size > maxBytes) {
      message(`PNG exceeds ${maxBytes} bytes.`, true);
      return;
    }
    let buffer;
    try {
      buffer = await file.arrayBuffer();
    } catch {
      if (ticket === revision) message("Could not read the selected PNG.", true);
      return;
    }
    // A newer selection or document action wins, regardless of file read order.
    if (ticket !== revision) return;
    const error = core.stageOpen(new Uint8Array(buffer));
    if (error) {
      message(error, true);
      return;
    }
    const replace = !dirty || window.confirm("Discard unsaved changes and open this PNG?");
    core.finishOpen(replace);
    if (replace) {
      showVariant(0);
      move(0, 0);
      render();
      message(`Opened ${file.name}.`);
    }
  }

  grid.addEventListener("pointerdown", event => {
    if (pointer !== null || event.button !== 0) return;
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
    render();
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
      case "Enter":
      case " ":
        if (pointer === null && !event.repeat && core.begin(x, y, ink())) {
          revision++;
          core.end(true);
          render();
        }
        break;
      default: return;
    }
    event.preventDefault();
  });

  pencil.addEventListener("click", () => selectTool(false));
  eraser.addEventListener("click", () => selectTool(true));
  guideToggle.addEventListener("change", () => element("guide").toggleAttribute("hidden", !guideToggle.checked));
  undo.addEventListener("click", () => { if (core.undo()) { revision++; render(); } });
  redo.addEventListener("click", () => { if (core.redo()) { revision++; render(); } });
  newButton.addEventListener("click", () => {
    revision++;
    const noun = setMode ? "set" : "tile";
    if (dirty && !window.confirm(`Discard unsaved changes and create a blank ${noun}?`)) return;
    core.newTile();
    showVariant(0);
    move(0, 0);
    render();
    message(`Created a blank ${noun}.`);
  });
  openButton.addEventListener("click", () => { revision++; fileInput.click(); });
  fileInput.addEventListener("change", () => {
    const file = fileInput.files?.[0];
    fileInput.value = "";
    if (file) void openPNG(file);
  });
  exportButton.addEventListener("click", () => download("tile.png"));
  downloadSet.addEventListener("click", () => download("tileset.png"));
  generateButton.addEventListener("click", () => {
    revision++;
    if (core.generateEdges(Number.parseInt(edgeColor.value.slice(1), 16))) {
      render();
      message("Generated edges on variants 0 to 14 from variant 15.");
    } else {
      message("Finish the stroke before generating edges.", true);
    }
  });
  map.addEventListener("pointerdown", event => {
    if (event.button !== 0) return;
    const rect = map.getBoundingClientRect();
    const cell = core.cellAt(Math.floor((event.clientX - rect.left) * previewWidth / rect.width), Math.floor((event.clientY - rect.top) * previewHeight / rect.height));
    if (cell < 0) return;
    event.preventDefault();
    map.focus({ preventScroll: true });
    toggleCell(cell % previewCells, Math.floor(cell / previewCells));
  });
  map.addEventListener("keydown", event => {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    switch (event.key) {
      case "ArrowLeft": moveCell(Math.max(0, cellX - 1), cellY); break;
      case "ArrowRight": moveCell(Math.min(previewCells - 1, cellX + 1), cellY); break;
      case "ArrowUp": moveCell(cellX, Math.max(0, cellY - 1)); break;
      case "ArrowDown": moveCell(cellX, Math.min(previewCells - 1, cellY + 1)); break;
      case "Enter":
      case " ":
        if (!event.repeat) toggleCell(cellX, cellY);
        break;
      default: return;
    }
    event.preventDefault();
  });
  modeTile.addEventListener("click", () => selectMode(false));
  modeSet.addEventListener("click", () => selectMode(true));

  /**
   * Hand the exported PNG to the browser.
   * @param {string} name - Suggested file name.
   */
  function download(name) {
    const bytes = core.exportPNG();
    if (typeof bytes === "string") {
      message(bytes, true);
      return;
    }
    const url = URL.createObjectURL(new Blob([bytes], { type: "image/png" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = name;
    link.click();
    // Let the browser consume the URL before releasing the blob.
    setTimeout(() => URL.revokeObjectURL(url), 0);
    core.markExported();
    render();
    message("PNG handed off to the browser for download.");
  }

  /**
   * Switch between the single tile and the tile set. Each keeps its own document.
   * @param {boolean} on - Whether to edit the set.
   */
  function selectMode(on) {
    if (on === setMode || pointer !== null) return;
    revision++;
    setMode = on;
    core.setMode(on);
    modeTile.setAttribute("aria-pressed", String(!on));
    modeSet.setAttribute("aria-pressed", String(on));
    for (const part of [setControls, variants, mapFigure]) part.toggleAttribute("hidden", !on);
    exportButton.toggleAttribute("hidden", on);
    newButton.textContent = on ? "New set" : "New tile";
    openButton.textContent = on ? "Open set PNG" : "Open PNG";
    moveCell(cellX, cellY);
    render();
    message(on ? "Tile set mode. Open a set or a plain tile, or draw variants." : "Single tile mode.");
  }

  /** @param {boolean} erase - Whether the next gesture will erase pixels. */
  function selectTool(erase) {
    erasing = erase;
    pencil.setAttribute("aria-pressed", String(!erase));
    eraser.setAttribute("aria-pressed", String(erase));
  }

  render();
  controls.disabled = false;
  setControls.disabled = false;
  moveCell(0, 0);
  grid.tabIndex = 0;
  map.tabIndex = 0;
  message("Ready. Draw a tile or open a PNG.");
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
  controls.disabled = true;
  setControls.disabled = true;
  grid.removeAttribute("tabindex");
  map.removeAttribute("tabindex");
  message(text, true);
}

start().catch(error => stop(error.message));
