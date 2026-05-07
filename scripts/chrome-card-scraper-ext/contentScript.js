function safeText(v) {
  if (!v) return "";
  return String(v).trim();
}

function uniqBy(arr, keyFn) {
  const out = [];
  const seen = new Set();
  for (const item of arr) {
    const k = keyFn(item);
    if (seen.has(k)) continue;
    seen.add(k);
    out.push(item);
  }
  return out;
}

function bestFilenameFromImg(img, absUrl) {
  const alt = safeText(img.getAttribute("alt"));
  if (alt) return alt;

  try {
    const u = new URL(absUrl);
    const last = u.pathname.split("/").filter(Boolean).pop();
    return last || "image";
  } catch {
    return "image";
  }
}

function scrapeCardImages() {
  const imgs = Array.from(
    document.querySelectorAll(".card-div img, .card-image img")
  );

  const items = imgs
    .map((img) => {
      const raw = img.getAttribute("src") || "";
      if (!raw) return null;
      const absUrl = new URL(raw, location.href).href;
      return {
        url: absUrl,
        filenameHint: bestFilenameFromImg(img, absUrl),
        w: Number(img.getAttribute("data-file-width") || img.getAttribute("width") || 0),
        h: Number(
          img.getAttribute("data-file-height") || img.getAttribute("height") || 0
        )
      };
    })
    .filter(Boolean);

  return uniqBy(items, (x) => x.url);
}

function logToBg(message, data) {
  try {
    chrome.runtime.sendMessage({
      type: "LOG",
      message,
      data,
      where: "content"
    });
  } catch {
    // ignore
  }
}

let runTimer = null;
let runTickInFlight = false;

async function runTick() {
  if (runTickInFlight) return;
  runTickInFlight = true;
  try {
    const items = scrapeCardImages();
    if (items.length) logToBg("tick: items", { count: items.length });
    chrome.runtime.sendMessage({ type: "FOUND_ITEMS", items });
  } catch (e) {
    logToBg("runTick error", { error: String(e?.message || e) });
  } finally {
    runTickInFlight = false;
  }
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (!msg || !msg.type) return;

  if (msg.type === "SCRAPE") {
    const all = scrapeCardImages();
    const limited =
      typeof msg.limit === "number"
        ? all.slice(0, Math.max(0, msg.limit))
        : all;
    logToBg(`scrape: found=${all.length} returned=${limited.length}`, {
      total: all.length,
      returned: limited.length
    });
    sendResponse({ items: limited });
    return;
  }

  if (msg.type === "START_LOOP") {
    if (runTimer) {
      sendResponse({ ok: true, running: true });
      return;
    }
    const everyMs = Math.max(500, Number(msg.everyMs) || 1500);
    runTimer = setInterval(runTick, everyMs);
    logToBg("loop: started", { everyMs });
    runTick();
    sendResponse({ ok: true, running: true });
    return;
  }

  if (msg.type === "STOP_LOOP") {
    if (runTimer) clearInterval(runTimer);
    runTimer = null;
    logToBg("loop: stopped");
    sendResponse({ ok: true, running: false });
    return;
  }
});
