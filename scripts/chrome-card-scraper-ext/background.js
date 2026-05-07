const STATE = {
  running: false,
  runningTabId: null,
  downloadedUrls: new Set(),
  downloadedNames: new Set(),
  logs: []
};

function nowTs() {
  const d = new Date();
  const p2 = (n) => String(n).padStart(2, "0");
  return `${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`;
}

function log(message, data) {
  const line = data ? `${nowTs()} ${message} ${JSON.stringify(data)}` : `${nowTs()} ${message}`;
  STATE.logs.push(line);
  if (STATE.logs.length > 250) STATE.logs.splice(0, STATE.logs.length - 250);
  console.log("[card-scraper]", message, data || "");
}

async function getActiveTabId() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!tab || typeof tab.id !== "number") throw new Error("No active tab");
  return tab.id;
}

async function ensureContentScript(tabId) {
  try {
    await chrome.scripting.executeScript({
      target: { tabId },
      files: ["contentScript.js"]
    });
  } catch (e) {
    // Some pages (chrome:// etc) are not injectable.
    throw new Error(`Cannot inject content script: ${e?.message || e}`);
  }
}

function sanitizeFilename(name) {
  const s = String(name || "image")
    .trim()
    .replace(/[<>:"/\\|?*\u0000-\u001F]/g, "_")
    .replace(/\s+/g, " ");

  return s.length ? s.slice(0, 120) : "image";
}

function filenameFromUrl(url) {
  try {
    const u = new URL(url);
    const last = u.pathname.split("/").filter(Boolean).pop();
    return last || "image";
  } catch {
    return "image";
  }
}

function ensureExt(name) {
  const lower = name.toLowerCase();
  if (/\.(png|jpg|jpeg|webp|gif|bmp|svg)$/.test(lower)) return name;
  return `${name}.png`;
}

function nameKeyForItem(item) {
  const base = sanitizeFilename(item.filenameHint || filenameFromUrl(item.url));
  return ensureExt(base).toLowerCase();
}

async function downloadOne(item) {
  const url = item.url;
  const nameKey = nameKeyForItem(item);
  if (STATE.downloadedNames.has(nameKey)) return { skipped: true, reason: "dup_name", nameKey };
  if (STATE.downloadedUrls.has(url)) return { skipped: true, reason: "dup_url", nameKey };

  const base = sanitizeFilename(item.filenameHint || filenameFromUrl(url));
  const filename = `card-scraper/${ensureExt(base)}`;

  try {
    const id = await chrome.downloads.download({
      url,
      filename,
      conflictAction: "overwrite",
      saveAs: false
    });
    STATE.downloadedUrls.add(url);
    STATE.downloadedNames.add(nameKey);
    return { skipped: false, downloadId: id, filename };
  } catch (e) {
    return { skipped: false, error: String(e?.message || e), filename };
  }
}

async function scrape(tabId, limit) {
  await ensureContentScript(tabId);
  const res = await chrome.tabs.sendMessage(tabId, { type: "SCRAPE", limit });
  return res?.items || [];
}

async function runOnce({ limit }) {
  const tabId = await getActiveTabId();
  const items = await scrape(tabId, limit);
  log("runOnce: items", { count: items.length, limit: limit ?? null });

  return await downloadMany(items);
}

async function downloadMany(items) {
  let downloaded = 0;
  let skipped = 0;
  let errors = 0;
  let dupNames = 0;

  for (const item of items) {
    const r = await downloadOne(item);
    if (r.skipped) {
      skipped++;
      if (r.reason === "dup_name") dupNames++;
      continue;
    }
    if (r.error) {
      errors++;
      log("download error", { url: item.url, error: r.error });
      continue;
    }
    downloaded++;
    log("download ok", { filename: r.filename });
  }

  log("download summary", { downloaded, skipped, dupNames, errors, found: items.length });
  return { downloaded, skipped, dupNames, errors, found: items.length };
}

async function startLoopOnActiveTab() {
  const tabId = await getActiveTabId();
  await ensureContentScript(tabId);
  await chrome.tabs.sendMessage(tabId, { type: "START_LOOP", everyMs: 1500 });
  STATE.running = true;
  STATE.runningTabId = tabId;
  log("loop: started", { tabId });
}

async function stopLoop() {
  const tabId = STATE.runningTabId;
  STATE.running = false;
  STATE.runningTabId = null;
  if (typeof tabId === "number") {
    try {
      await ensureContentScript(tabId);
      await chrome.tabs.sendMessage(tabId, { type: "STOP_LOOP" });
    } catch (e) {
      log("loop: stop error", { error: String(e?.message || e) });
    }
  }
  log("loop: stopped");
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  (async () => {
    if (!msg || !msg.type) return;

    if (msg.type === "LOG") {
      log(msg.message, msg.data ? { ...msg.data, where: msg.where } : { where: msg.where });
      sendResponse({ ok: true });
      return;
    }

    if (msg.type === "FOUND_ITEMS") {
      const items = Array.isArray(msg.items) ? msg.items : [];
      if (!items.length) {
        sendResponse({
          ok: true,
          result: { downloaded: 0, skipped: 0, dupNames: 0, errors: 0, found: 0 }
        });
        return;
      }
      const res = await downloadMany(items);
      if (STATE.running && res.downloaded === 0 && res.dupNames > 0) {
        log("auto-stop: duplicate names, no new downloads", { dupNames: res.dupNames });
        await stopLoop();
      }
      sendResponse({ ok: true, result: res });
      return;
    }

    if (msg.type === "GET_STATE") {
      sendResponse({
        ok: true,
        state: { running: STATE.running, logs: STATE.logs.slice(-250) }
      });
      return;
    }

    if (msg.type === "CLEAR_LOGS") {
      STATE.logs = [];
      log("logs cleared");
      sendResponse({ ok: true });
      return;
    }

    if (msg.type === "TEST") {
      await stopLoop();
      const res = await runOnce({ limit: Number(msg.limit) || 5 });
      sendResponse({ ok: true, result: res });
      return;
    }

    if (msg.type === "START") {
      await startLoopOnActiveTab();
      sendResponse({ ok: true });
      return;
    }

    if (msg.type === "STOP") {
      await stopLoop();
      sendResponse({ ok: true });
      return;
    }
  })().catch((e) => {
    log("message error", { error: String(e?.message || e), type: msg?.type || null });
    sendResponse({ ok: false, error: String(e?.message || e) });
  });

  return true;
});
