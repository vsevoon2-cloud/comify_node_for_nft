import { useCallback, useEffect, useState } from "react";
import * as api from "./api";
import type { AssetDetail, AssetListItem, DesktopConfig, HealthStatus } from "./api";

export default function App() {
  const [cfg, setCfg] = useState<DesktopConfig | null>(null);
  const [health, setHealth] = useState<HealthStatus | null>(null);
  const [prompt, setPrompt] = useState("test from desktop");
  const [provider, setProvider] = useState("echo");
  const [negative, setNegative] = useState("");
  const [mode, setMode] = useState<"auto" | "api">("auto");
  const [busy, setBusy] = useState(false);
  const [lastGen, setLastGen] = useState<api.GenerateAssetResult | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const [assets, setAssets] = useState<AssetListItem[]>([]);
  const [pageToken, setPageToken] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [detail, setDetail] = useState<AssetDetail | null>(null);

  const [newTag, setNewTag] = useState("");
  const [annType, setAnnType] = useState("note");
  const [annText, setAnnText] = useState("");
  const [annBy, setAnnBy] = useState("desktop-tester");

  const loadCfg = useCallback(async () => {
    try {
      setCfg(await api.getRuntimeConfig());
    } catch (e) {
      setErr(String(e));
    }
  }, []);

  const refreshHealth = useCallback(async () => {
    try {
      setHealth(await api.checkBackendHealth());
    } catch (e) {
      setHealth({
        executionRouterOk: false,
        metadataOk: false,
        executionRouterError: String(e),
        metadataError: null,
      });
    }
  }, []);

  const refreshList = useCallback(async () => {
    try {
      const r = await api.listAssets(20, null);
      setAssets(r.assets);
      setPageToken(r.nextPageToken || null);
      setErr(null);
    } catch (e) {
      setErr(String(e));
    }
  }, []);

  useEffect(() => {
    void loadCfg();
    void refreshHealth();
    void refreshList();
  }, [loadCfg, refreshHealth, refreshList]);

  useEffect(() => {
    if (!selectedId) {
      setDetail(null);
      return;
    }
    void (async () => {
      try {
        setDetail(await api.getAsset(selectedId));
        setErr(null);
      } catch (e) {
        setErr(String(e));
      }
    })();
  }, [selectedId]);

  async function saveEndpoints() {
    if (!cfg) return;
    setBusy(true);
    setErr(null);
    try {
      await api.saveRuntimeConfig(cfg);
      await refreshHealth();
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function onGenerate() {
    setBusy(true);
    setErr(null);
    setLastGen(null);
    try {
      const r = await api.generateAsset({
        prompt,
        preferredProvider: provider || undefined,
        negativePrompt: negative || undefined,
        mode,
      });
      setLastGen(r);
      if (r.assetId) setSelectedId(r.assetId);
      await refreshList();
      if (r.assetId) {
        setDetail(await api.getAsset(r.assetId));
      }
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function onAddTag() {
    if (!selectedId || !newTag.trim()) return;
    setBusy(true);
    setErr(null);
    try {
      await api.addTag({ assetId: selectedId, value: newTag.trim(), confidence: 1 });
      setNewTag("");
      setDetail(await api.getAsset(selectedId));
      await refreshList();
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function onAddAnn() {
    if (!selectedId || !annText.trim()) return;
    setBusy(true);
    setErr(null);
    try {
      await api.addAnnotation({
        assetId: selectedId,
        annotationType: annType || "note",
        text: annText.trim(),
        createdBy: annBy || "anon",
      });
      setAnnText("");
      setDetail(await api.getAsset(selectedId));
    } catch (e) {
      setErr(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="app">
      <header>
        <h1>AINFT Desktop (MVP tester)</h1>
        <div className="row">
          <button type="button" onClick={() => void refreshHealth()}>
            Health
          </button>
          <button type="button" onClick={() => void refreshList()}>
            Refresh list
          </button>
        </div>
      </header>

      <div className="layout">
        <div className="panel stack">
          <h2>Generate</h2>
          <div>
            <label>Prompt</label>
            <textarea value={prompt} onChange={(e) => setPrompt(e.target.value)} />
          </div>
          <div className="row">
            <div style={{ flex: 1 }}>
              <label>Preferred provider</label>
              <input
                value={provider}
                onChange={(e) => setProvider(e.target.value)}
                placeholder="echo | openrouter"
              />
            </div>
            <div>
              <label>Mode</label>
              <select value={mode} onChange={(e) => setMode(e.target.value as "auto" | "api")}>
                <option value="auto">auto (fallback)</option>
                <option value="api">api (no echo fallback)</option>
              </select>
            </div>
          </div>
          <div>
            <label>Negative prompt (optional)</label>
            <input value={negative} onChange={(e) => setNegative(e.target.value)} />
          </div>
          <button type="button" className="primary" disabled={busy} onClick={() => void onGenerate()}>
            Generate
          </button>
          {lastGen && (
            <div className="muted">
              <div>
                status: {lastGen.status} · {lastGen.providerUsed} / {lastGen.modelUsed}
              </div>
              <div>asset: {lastGen.assetId}</div>
              <div className="muted" style={{ wordBreak: "break-all" }}>
                {lastGen.contentUri}
              </div>
              {lastGen.errorMessage ? <div className="error">{lastGen.errorMessage}</div> : null}
            </div>
          )}

          <h2>Assets</h2>
          <ul className="asset-list">
            {assets.map((a) => (
              <li
                key={a.id}
                className={a.id === selectedId ? "active" : ""}
                onClick={() => setSelectedId(a.id)}
              >
                <div style={{ fontWeight: 600 }}>{a.id.slice(0, 8)}…</div>
                <div className="muted">{a.prompt.slice(0, 80)}</div>
                <div className="muted">
                  {a.provider} · {a.status}
                </div>
              </li>
            ))}
          </ul>
          {pageToken ? (
            <button
              type="button"
              disabled={busy}
              onClick={() =>
                void (async () => {
                  try {
                    const r = await api.listAssets(20, pageToken);
                    setAssets((prev) => [...prev, ...r.assets]);
                    setPageToken(r.nextPageToken || null);
                  } catch (e) {
                    setErr(String(e));
                  }
                })()
              }
            >
              Load more
            </button>
          ) : null}

          <h2>Endpoints</h2>
          {cfg && (
            <div className="stack">
              <div>
                <label>Execution router (gRPC)</label>
                <input
                  value={cfg.executionRouterUrl}
                  onChange={(e) => setCfg({ ...cfg, executionRouterUrl: e.target.value })}
                />
              </div>
              <div>
                <label>Metadata (gRPC)</label>
                <input
                  value={cfg.metadataUrl}
                  onChange={(e) => setCfg({ ...cfg, metadataUrl: e.target.value })}
                />
              </div>
              <button type="button" disabled={busy} onClick={() => void saveEndpoints()}>
                Save endpoints
              </button>
            </div>
          )}
        </div>

        <div className="side stack">
          <h2>Diagnostics</h2>
          {health && (
            <div className="stack muted">
              <div>
                execution-router:{" "}
                <span className={health.executionRouterOk ? "ok" : "bad"}>
                  {health.executionRouterOk ? "ok" : "fail"}
                </span>
                {health.executionRouterError ? (
                  <div className="error">{health.executionRouterError}</div>
                ) : null}
              </div>
              <div>
                metadata:{" "}
                <span className={health.metadataOk ? "ok" : "bad"}>
                  {health.metadataOk ? "ok" : "fail"}
                </span>
                {health.metadataError ? <div className="error">{health.metadataError}</div> : null}
              </div>
            </div>
          )}

          <h2>Asset detail</h2>
          {err ? <div className="error">{err}</div> : null}
          {detail ? (
            <>
              {detail.asset.contentUri ? (
                <img className="preview" src={detail.asset.contentUri} alt="" />
              ) : null}
              <div className="muted" style={{ wordBreak: "break-all" }}>
                {detail.asset.contentUri}
              </div>
              <p>{detail.asset.prompt}</p>
              <div className="muted">
                {detail.asset.provider} · {detail.asset.model} · {detail.asset.sourceType}
              </div>
              <h3>Tags</h3>
              <div>
                {detail.tags.map((t) => (
                  <span key={t.id} className="tag">
                    {t.value} ({t.source})
                  </span>
                ))}
              </div>
              <h3>Annotations</h3>
              <ul className="muted">
                {detail.annotations.map((a) => (
                  <li key={a.id}>
                    [{a.annotationType}] {a.text} — {a.createdBy}
                  </li>
                ))}
              </ul>

              <h3>Add tag</h3>
              <div className="row">
                <input value={newTag} onChange={(e) => setNewTag(e.target.value)} placeholder="tag" />
                <button type="button" disabled={busy} onClick={() => void onAddTag()}>
                  Add
                </button>
              </div>
              <h3>Add annotation</h3>
              <div>
                <label>Type</label>
                <input value={annType} onChange={(e) => setAnnType(e.target.value)} />
              </div>
              <div>
                <label>Text</label>
                <textarea value={annText} onChange={(e) => setAnnText(e.target.value)} />
              </div>
              <div>
                <label>Created by</label>
                <input value={annBy} onChange={(e) => setAnnBy(e.target.value)} />
              </div>
              <button type="button" disabled={busy} onClick={() => void onAddAnn()}>
                Add annotation
              </button>
            </>
          ) : (
            <p className="muted">Select an asset from the list.</p>
          )}
        </div>
      </div>
    </div>
  );
}
