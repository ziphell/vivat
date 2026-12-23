# Motion plugin examples

Runnable examples for vivat's global motion plugin library (`$VIVAT_HOME/motion/<namespace>/<name>/`).
Read the full contract with `vivat motion guide`.

## acme/video-card

Canvas2D example showing image and video asset parameters:

- `video` — `asset:asset_<id>`, a plugin-relative file, or an http(s)/data URL. Frames are fetched
  with `await host.videoFrame(ref, time)` and drawn into a rounded card.
- `image` — fallback still (`await host.loadImage(ref)`).
- `title` / `accent` / `mode=float|zoom` / `duration`.

Workflow:

```text
vivat motion validate examples/motion-plugins/acme/video-card
vivat motion test examples/motion-plugins/acme/video-card --out preview.png
vivat motion install examples/motion-plugins/acme/video-card
vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"acme/video-card","at":0,"for":4,"params":{"video":"asset:asset_<video id>","title":"ACME VIDEO CARD"}}]'
vivat motion pack examples/motion-plugins/acme/video-card --out acme-video-card.zip
vivat motion remove acme/video-card
```

Notes:

- `vivat motion test` renders with default params (no assets supplied, so the placeholder card is shown).
- Install requires the `id` field in `component.json` (`acme/video-card`).
- Images and videos are resolved by the render page host (`host.loadImage` / `host.videoFrame`);
  component code must not call `fetch`, `Date`, timers or `Math.random` (see `vivat motion guide`).
- Video frames seek the HTML video element to `time` (seconds from the overlay start); keep clips
  short for real-time export performance.
