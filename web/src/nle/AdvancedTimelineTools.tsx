import { useEffect, useState } from 'react';
import { get, post, type Asset } from '../api';
import { JsonView } from '../components/JsonView';
import { MediaPreview } from '../components/MediaCard';
import { errorText, useToast } from '../components/Toast';

const enc = (s: string) => encodeURIComponent(s);

export function AdvancedTimelineTools({ timelinePath }: { timelinePath?: string }) {
  const push = useToast();
  const [path, setPath] = useState(() => {
    if (timelinePath) return timelinePath;
    try {
      return localStorage.getItem('vivat.timelinePath') || '';
    } catch {
      return '';
    }
  });
  const [previewUrl, setPreviewUrl] = useState('');
  const [stateData, setStateData] = useState<any>(null);
  const [checkData, setCheckData] = useState<any>(null);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');

  const [opsText, setOpsText] = useState('[]');
  const [expectedRev, setExpectedRev] = useState('');
  const [applyDryRun, setApplyDryRun] = useState(false);
  const [applyRes, setApplyRes] = useState<any>(null);

  const [snapAt, setSnapAt] = useState('0');
  const [snapMaxEdge, setSnapMaxEdge] = useState('768');
  const [snapTransparent, setSnapTransparent] = useState(false);
  const [snapFormat, setSnapFormat] = useState('');
  const [snapRes, setSnapRes] = useState<any>(null);

  const [sbEvery, setSbEvery] = useState('1');
  const [sbColumns, setSbColumns] = useState('4');
  const [sbRes, setSbRes] = useState<any>(null);

  const [expContainer, setExpContainer] = useState('mp4');
  const [expQuality, setExpQuality] = useState('');
  const [expLoudness, setExpLoudness] = useState('');
  const [expAudioOnly, setExpAudioOnly] = useState(false);
  const [expTransparent, setExpTransparent] = useState(false);
  const [expRes, setExpRes] = useState<any>(null);

  useEffect(() => {
    if (timelinePath) setPath(timelinePath);
  }, [timelinePath]);

  useEffect(() => {
    try {
      if (path) localStorage.setItem('vivat.timelinePath', path);
    } catch {
      /* ignore */
    }
  }, [path]);

  const withBusy = async (tag: string, fn: () => Promise<void>) => {
    setBusy(tag);
    setError('');
    try {
      await fn();
    } catch (e) {
      const msg = errorText(e);
      setError(msg);
      push(msg, 'err');
    } finally {
      setBusy('');
    }
  };

  const needPath = () => {
    if (!path.trim()) {
      push('enter a timeline path first (directory holding index.tlml.html, or the file itself)', 'err');
      return false;
    }
    return true;
  };

  const doPreview = () =>
    withBusy('preview', async () => {
      if (!needPath()) return;
      const r = await get('/api/timeline/preview?path=' + enc(path.trim()));
      setPreviewUrl(r.url);
    });
  const doCheck = () =>
    withBusy('check', async () => {
      if (!needPath()) return;
      setCheckData(await get('/api/timeline/check?path=' + enc(path.trim())));
    });
  const doState = () =>
    withBusy('state', async () => {
      if (!needPath()) return;
      const r = await get('/api/timeline/state?path=' + enc(path.trim()));
      setStateData(r);
      if (typeof r.revision === 'number' || typeof r.revision === 'string') setExpectedRev(String(r.revision));
    });
  const doApply = () =>
    withBusy('apply', async () => {
      if (!needPath()) return;
      let ops: any;
      try {
        ops = JSON.parse(opsText);
      } catch (e: any) {
        throw new Error('ops must be valid JSON: ' + e.message);
      }
      if (!Array.isArray(ops) || ops.length === 0) throw new Error('ops must be a non-empty JSON array of operations');
      const body: Record<string, any> = { path: path.trim(), ops, dry_run: applyDryRun };
      if (expectedRev.trim() !== '') body.expected_revision = Number(expectedRev);
      const r = await post('/api/timeline/apply', body);
      setApplyRes(r);
      push(r.dryRun ? 'apply dry-run ok' : 'applied ' + r.applied + ' op(s) — revision ' + r.revision, 'ok');
      if (typeof r.revision === 'number') setExpectedRev(String(r.revision));
    });
  const doSnapshot = () =>
    withBusy('snapshot', async () => {
      if (!needPath()) return;
      const r = await post('/api/timeline/snapshot', {
        path: path.trim(),
        at: Number(snapAt) || 0,
        max_edge: Number(snapMaxEdge) || 0,
        transparent: snapTransparent,
        ...(snapFormat ? { format: snapFormat } : {}),
      });
      setSnapRes(r);
      push('snapshot rendered', 'ok');
    });
  const doStoryboard = () =>
    withBusy('storyboard', async () => {
      if (!needPath()) return;
      const r = await post('/api/timeline/storyboard', {
        path: path.trim(),
        every: Number(sbEvery) || 0,
        columns: Number(sbColumns) || 0,
      });
      setSbRes(r);
      push('storyboard rendered', 'ok');
    });
  const doExport = () =>
    withBusy('export', async () => {
      if (!needPath()) return;
      const r = await post('/api/timeline/export', {
        path: path.trim(),
        container: expContainer,
        quality: expQuality,
        ...(expLoudness ? { loudness_target: Number(expLoudness) } : {}),
        audio_only: expAudioOnly,
        ...(expTransparent ? { transparent: true } : {}),
      });
      setExpRes(r);
      push('export finished', 'ok');
    });

  const assetCard = (res: any) => {
    if (!res || (!res.asset && !res.dataUrl)) return null;
    const a = res.asset as Asset | undefined;
    return (
      <div className="card" style={{ marginTop: 8 }}>
        <JsonView value={{ mime: res.mime, bytes: res.bytes || res.size, chunks: res.chunks, duration: res.duration, warnings: res.warnings, scratch: res.scratch }} />
        {a ? <MediaPreview asset={a} /> : <img src={res.dataUrl} alt="preview" style={{ maxWidth: '100%' }} />}
      </div>
    );
  };

  return (
    <div>
      <h2>Timeline</h2>
      <div className="card">
        <div className="row top-align">
          <label className="field grow" style={{ flex: 1 }}>
            <span className="lab">Timeline path (directory holding index.tlml.html, or the file itself)</span>
            <input value={path} onChange={(e) => setPath(e.target.value)} placeholder="C:\\path\\to\\cut    or    ./cut/index.tlml.html" />
          </label>
        </div>
        <div className="row" style={{ marginTop: 8 }}>
          <button className="primary" disabled={busy === 'preview'} onClick={doPreview}>Preview</button>
          <button disabled={busy === 'check'} onClick={doCheck}>Check</button>
          <button disabled={busy === 'state'} onClick={doState}>State</button>
          <button disabled={busy === 'snapshot'} onClick={doSnapshot}>Snapshot</button>
          <button disabled={busy === 'storyboard'} onClick={doStoryboard}>Storyboard</button>
          <button disabled={busy === 'export'} onClick={doExport}>Export</button>
          {busy && <span className="muted">working: {busy}…</span>}
        </div>
        {error && <div style={{ color: 'var(--err)', marginTop: 8 }}>{error}</div>}
      </div>

      {previewUrl && (
        <div className="card">
          <h3>Preview</h3>
          {/* The container takes whatever box it is given; the player page keeps the picture's
              own ratio inside it and greys the rest. */}
          <div style={{ overflow: 'hidden', borderRadius: 8, background: '#171717' }}>
            <iframe
              className="preview"
              src={previewUrl}
              title="timeline preview"
              onLoad={(event) => {
                const frame = event.currentTarget;
                try {
                  frame.focus({ preventScroll: true });
                } catch {
                  /* older browsers: focus without options */
                  frame.focus();
                }
              }}
              style={{ display: 'block', width: '100%', height: 420, border: 0, background: '#171717' }}
            />
          </div>
        </div>
      )}

      <div className="card">
        <h3>Apply ops</h3>
        <p className="muted">
          Same ops as <code>vivat timeline apply</code> / <code>vivat_timeline</code>: a JSON array of operation objects (e.g. <code>{'[{"op":"trim_clip","id":"clip-1","duration":2}]'}</code>).
          Writes against the revision you read; a stale <code>expected_revision</code> is refused with 409.
        </p>
        <label className="field">
          <span className="lab">ops (JSON array)</span>
          <textarea rows={5} value={opsText} onChange={(e) => setOpsText(e.target.value)} />
        </label>
        <div className="row" style={{ marginTop: 8 }}>
          <label className="field" style={{ maxWidth: 160 }}>
            <span className="lab">expected_revision</span>
            <input value={expectedRev} onChange={(e) => setExpectedRev(e.target.value)} placeholder="(optional)" />
          </label>
          <label className="row gap-sm" style={{ marginTop: 18 }}>
            <input type="checkbox" checked={applyDryRun} onChange={(e) => setApplyDryRun(e.target.checked)} /> dry run
          </label>
          <button className="primary" style={{ marginTop: 18 }} disabled={busy === 'apply'} onClick={doApply}>
            {busy === 'apply' ? 'applying…' : 'Apply'}
          </button>
        </div>
        {applyRes && (
          <div style={{ marginTop: 10 }}>
            {applyRes.diff && (
              <>
                <h3>Diff</h3>
                <pre className="text">{applyRes.diff}</pre>
              </>
            )}
            <details>
              <summary>apply result JSON</summary>
              <JsonView value={applyRes} />
            </details>
          </div>
        )}
      </div>

      <div className="split">
        <div className="card">
          <h3>Snapshot</h3>
          <div className="row top-align">
            <label className="field grow">at (s)<input type="number" value={snapAt} onChange={(e) => setSnapAt(e.target.value)} /></label>
            <label className="field grow">max_edge<input type="number" value={snapMaxEdge} onChange={(e) => setSnapMaxEdge(e.target.value)} /></label>
            <label className="field" style={{ maxWidth: 120 }}>
              <span className="lab">format</span>
              <select value={snapFormat} onChange={(e) => setSnapFormat(e.target.value)}>
                <option value="">auto</option>
                <option value="jpeg">jpeg</option>
                <option value="png">png</option>
                <option value="webp">webp</option>
              </select>
            </label>
            <label className="row gap-sm" style={{ marginTop: 18 }}>
              <input type="checkbox" checked={snapTransparent} onChange={(e) => setSnapTransparent(e.target.checked)} /> transparent
            </label>
          </div>
          {snapRes && assetCard(snapRes)}
          {snapRes && <details><summary>raw</summary><JsonView value={snapRes} /></details>}
        </div>
        <div className="card">
          <h3>Storyboard</h3>
          <div className="row top-align">
            <label className="field grow">every (s)<input type="number" value={sbEvery} onChange={(e) => setSbEvery(e.target.value)} /></label>
            <label className="field grow">columns<input type="number" value={sbColumns} onChange={(e) => setSbColumns(e.target.value)} /></label>
          </div>
          {sbRes && assetCard(sbRes)}
          {sbRes && <details><summary>raw</summary><JsonView value={sbRes} /></details>}
        </div>
      </div>

      <div className="card">
        <h3>Export</h3>
        <div className="row top-align">
          <label className="field" style={{ maxWidth: 160 }}>
            <span className="lab">container</span>
            <select value={expContainer} onChange={(e) => setExpContainer(e.target.value)}>
              <option value="mp4">mp4</option>
              <option value="webm">webm</option>
              <option value="gif">gif (transparent sticker)</option>
              <option value="webp">webp (transparent sticker, 8-bit alpha)</option>
            </select>
          </label>
          <label className="field grow">quality<input value={expQuality} onChange={(e) => setExpQuality(e.target.value)} placeholder="e.g. high" /></label>
          <label className="field" style={{ maxWidth: 190 }}>
            <span className="lab">loudness</span>
            <select value={expLoudness} onChange={(e) => setExpLoudness(e.target.value)}>
              <option value="">as mixed</option>
              <option value="-14">-14 LUFS · short video</option>
              <option value="-16">-16 LUFS · podcast</option>
              <option value="-23">-23 LUFS · broadcast</option>
            </select>
          </label>
          <label className="row gap-sm" style={{ marginTop: 18 }}>
            <input type="checkbox" checked={expAudioOnly} onChange={(e) => setExpAudioOnly(e.target.checked)} /> audio only
          </label>
          <label className="row gap-sm" style={{ marginTop: 18 }} title="keep alpha as WebM VP9/VP8 alpha (container webm only)">
            <input type="checkbox" checked={expTransparent} onChange={(e) => setExpTransparent(e.target.checked)} /> transparent
          </label>
        </div>
        {expRes && assetCard(expRes)}
        {expRes?.loudness && (
          <div className="muted" style={{ marginTop: 6 }}>
            loudness target {expRes.loudness.target} LUFS · actual{' '}
            {expRes.loudness.integratedLufs == null ? '—' : expRes.loudness.integratedLufs.toFixed(1)} LUFS
          </div>
        )}
        {expRes && <details><summary>raw</summary><JsonView value={expRes} /></details>}
      </div>

      {stateData && (
        <div className="card">
          <h3>State <span className="badge">revision {stateData.revision}</span></h3>
          <div className="kv">
            <span className="k">size</span><span className="v">{stateData.width}×{stateData.height} @ {stateData.fps} fps</span>
            <span className="k">duration</span><span className="v">{stateData.duration}s</span>
            <span className="k">tracks</span><span className="v">{(stateData.tracks || []).length}</span>
            <span className="k">clips</span><span className="v">{(stateData.clips || []).length}</span>
            <span className="k">overlays</span><span className="v">{(stateData.overlays || []).length}</span>
          </div>
          {(stateData.warnings || []).length > 0 && <div className="muted">warnings: {(stateData.warnings || []).join('; ')}</div>}
          <details>
            <summary>state JSON</summary>
            <JsonView value={stateData} />
          </details>
        </div>
      )}
      {checkData && (
        <div className="card">
          <h3>Check</h3>
          <JsonView value={checkData} />
        </div>
      )}
    </div>
  );
}
