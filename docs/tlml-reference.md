# TLML reference (vivat timelines)

A timeline is a directory holding `index.tlml.html` (the source) plus
`timeline-runtime.js` (the embedded preview runtime written by `timeline create`).
Read the machine-readable field list with `vivat timeline vocabulary --json`
(`commandCatalog` has every op, its fields, ranges and an example).

Edit loop: `timeline state` → `timeline apply --dry-run` → `timeline apply
--expected-revision N` → `timeline check` → `timeline snapshot/export`.

## 1. Time, frame grid and coordinates

- Every time is **seconds** (float). TLML attributes also accept `4s`, `120f`
  and `25%`; ops take numbers, and `at`/`for` also accept time strings.
- `timeline apply` snaps the result to the frame grid (`SnapToFrame`, 1/fps):
  clip edges, overlays, keyframes, volume points, transitions, markers and mask
  keyframes. Adjacent clips that touched before snapping stay touching (the
  cut is snapped as one edge), so quantization never opens a one-frame overlap.
  A duration never snaps to zero frames.
- Clips on one track must not overlap. `timeline check` reports
  `clip-overlap` with the overlap in frames and seconds (`overlaps by 1 frame
  (0.033s)`). Fix by moving the later clip's `at` to the earlier clip's end.
- Positions and sizes in overlays and masks are **fractions of the
  composition** (0..1), not pixels. `box {x,y,w,h}`, masks (`x,y,width,height`)
  and overlay keyframes (`x,y`) all use the frame's fractions.
- A clip's `in` is the source offset (seconds) and `for` is its length on the
  timeline. `speed` stretches `for` over the source (`for = (source span) /
  speed`). `freeze` holds the first frame.
- `fit` (TLML `<clip fit="…">`, `add_clip`/`set_transform` field) decides how a
  picture whose aspect ratio differs from the composition fills it: `contain`
  (default) letterboxes the whole picture, `cover` fills the frame and crops
  the overflow, `fill` stretches each axis. A letterboxing fit on a mismatched
  source raises a `clip-letterbox` warning in `timeline check`.
- Op aliases: `at` = `start`, `for` = `duration` everywhere (add_clip,
  move_clip, add_overlay, update_overlay, add_subtitles cues `start/end`).

## 2. Tracks and paint order

- Track kinds: `video`, `audio`, `caption`, `text`, `graphics`.
- **Later tracks paint above earlier tracks.** `add_track` without `at` lands
  above the tracks of its kind (a second video track sits above V1).
- `hidden` drops a track's picture only; sound is controlled by `muted`,
  `solo` and `volume` (a hidden audio track is treated as silent).
- Clips go on video/audio tracks; overlay items go on caption/text/graphics
  tracks: `caption` (subtitles), `text` (titles), `media`/`motion`/`shape`
  (graphics).

## 3. Transitions (`set_transition`, `clear_transition`)

- A picture transition **belongs to the incoming clip** (the clip that starts
  at the cut). It blends the previous clip on the same track into it; the
  first clip on a track has no predecessor, so its transition does nothing.
- It is **centred on the cut and does not change any duration**: the last
  `duration/2` of the outgoing clip and the first `duration/2` of the
  incoming clip are mixed over each other. Two 2.000s clips cut at 2.000s with
  a `0.3s` transition still end at 4.000s; the blend spans 1.85–2.15s.
- Kinds: `crossfade`, `dip-black`, `dip-white`, `slide-left`, `wipe-left`,
  `zoom`. Default duration 0.5s; `duration` is the full length of the blend.
- Sound crossfades are separate: `set_audio_transition` (`kind: crossfade`,
  `duration`; the incoming clip must start exactly where the previous one on
  the same track ends) and `set_master_fade` (whole mix fade in/out).
- Example:
  `{"op":"set_transition","id":"s2","kind":"wipe-left","duration":0.3}`
  (incoming clip `s2`).

## 4. Effects and chroma key (`set_effect`)

- `set_effect` merges into the clip's effect: grade (`preset` from
  `cinema|cool|fade|mono|vivid|warm`, `brightness`, `contrast`, `saturation`,
  `hue`, `blur`), regional blur (`regions`), chroma key (`key`, `clearKey`),
  sticker outline (`outline`, `clearOutline`), or `clear` to reset.
- **Pixel order** on the clip layer: source picture → chroma key → grade (when
  both are set, the key runs on source colours first) → outline → regional
  blur → masks → track blend mode.
- **Chroma key** (`key: {color, similarity?, softness?, spill?}`):
  - The screen colour is a `#rrggbb` hex string. Defaults: `color #00ff00`,
    `similarity 0.25`, `softness 0.1`, `spill 0.5` (all clamped 0..1).
  - Pixels are compared on the **BT.601 CbCr chroma plane** (chroma, not
    brightness): a pixel whose chroma distance from the key is `<= similarity`
    (fraction of the 128-unit chroma excursion) is cut to transparent; across
    the next `softness` the alpha fades from cut to kept (the edge).
  - Near the cut, pixels whose chroma points along the screen hue are treated
    as a subject/screen mix: alpha is lowered and colour is unmixed from the
    screen colour. `spill` then pulls the remaining screen-hue tint out of
    kept pixels (directional despill; other hues are left alone).
  - **Shadowed screen rule**: a pixel whose RGB colour ratios match the key
    colour at *any* brightness (tolerance `similarity * 0.12`) is also cut.
    That removes shadows on the screen, but it is also why raising
    `similarity` too far starts cutting dark subjects whose colour ratio
    resembles the screen (holes in a black dress).
  - Start from the **measured** screen colour (e.g. `#008549`), not pure
    `#00ff00`. Working values from a real green screen: `similarity 0.18`,
    `softness 0.08`, `spill 0.6`. `clearKey: true` keeps the grade.
- Example:
  `{"op":"set_effect","id":"s2","key":{"color":"#008549","similarity":0.18,"softness":0.08,"spill":0.6}}`

## 5. Masks (`set_mask`, `clear_mask`)

- A mask is a shape attached to one clip's painted picture, stored in
  composition fractions (`x, y, width, height` 0..1; `shape` is `rectangle`,
  `ellipse` or `polygon` with `points [{x,y}]` normalized in the bounds).
- **One mask per clip in the op surface.** The first `set_mask` for a clip
  creates it (`mask-1`, `mask-2`, …); any later `set_mask` for the same clip —
  with or without an id — **updates that same mask in place**, it does not add
  a second mask. Use `clear_mask` to remove it. (The document/runtime model
  holds a per-clip mask list and the TLML file can carry several `<mask>`
  elements; `timeline check` and the compositor apply them in document order.)
- `combine` decides how a shape joins the matte, in document order:
  - `add` paints the shape (white = visible),
  - `subtract` cuts the shape away,
  - `intersect` clips the matte to the overlap with the shape.
  A leading `subtract`/`intersect` starts from a full-frame matte so the first
  shape has something to cut or clip. `inverted: true` is the legacy spelling
  of `subtract`.
- `feather` is a blur radius in **pixels** applied to the shape as it is
  painted (soft edge inward and outward, not a geometry change). `expansion`
  grows (+) or shrinks (−) the shape by pixels keeping its centre.
- `opacity` scales the shape's contribution; `keyframes [{time,x,y,width,
  height,opacity?,easing?}]` animate the bounds in clip-local seconds.
- Example (cut the dark corners of a keyed shot):
  `{"op":"set_mask","id":"s2","shape":"rectangle","x":0,"y":0,"width":1,"height":0.92,"feather":40,"combine":"subtract"}`

## 6. Keyframes

- **Clip placement keyframes** (`set_keyframes`): clip-local seconds (`time: 0`
  is the clip's start, not timeline time). Entry
  `{time, transform:{x?, y?, scale?, rotation?, radius?, flipX?}, opacity?,
  easing?}`; values interpolate between adjacent keys. `x`/`y` offsets are
  fractions of the frame, `scale` is a multiplier (default 1), `rotation` is
  degrees, `radius` is the rounded-corner fraction (0..0.5). `easing` is one
  of `linear`, `ease-in`, `ease-out`, `ease-in-out`. Top-level aliases `x`,
  `y`, `scale`, `rotate`, `border-radius` are accepted. Maximum 50 keyframes.
  `clear_keyframes` removes them.
- **Overlay keyframes** (`set_overlay_keyframes` or `keyframes` on
  add_overlay/update_overlay): `at` is seconds from the overlay's start;
  fields `x, y` (box fractions), `scale`, `rotate` (deg), `opacity`
  (0..1), `easing` (per segment, default linear). They compose with the
  overlay's preset `animation` (offsets/rotate add, scale/opacity multiply).
- **Mask keyframes** (`set_mask.keyframes`): `{time, x, y, width, height,
  opacity?, easing?}` in clip-local seconds.
- **Volume automation** (`set_automation`) uses clip-local `{time, value}`.

## 7. Overlays (text, captions, media, motion, shapes)

- Fields: `kind` (`caption|text|media|motion|shape`), `text`, `src`, `at`,
  `for`, `box`, `preset` (`subtitle|title|label|neon`), `style`, `opacity`,
  `animation` (`preset fade|slide-*|scale|typewriter`, `inDuration`,
  `outDuration`, `delay`, `easing`, `distance`, `loop none|pulse|float|sway|spin`,
  `loopPeriod`), `keyframes`, `frame` (media picture-in-picture border).
- `update_overlay` changes an existing overlay: pass fields top-level or inside
  a `change{...}` object. Unknown fields are an error, and a call that leaves
  every field unchanged is an error (no revision is consumed, nothing is
  written). `style` and `box` merge per key; `animation`/`keyframes` replace.
- Font policy: `style.fontFamily` must be a commercial-safe project font
  (catalog ids such as `noto-sans-sc`; see `timeline fonts`); restricted
  families are refused on write and by `timeline check`.
- Subtitles: `add_subtitles` (SRT text, SRT asset, or `cues[{start,end,text}]`),
  `shift_subtitles`, `replace_subtitle_text`, `style_subtitles`,
  `dedupe_subtitles`, `clear_subtitles`.

## 8. State, check and rendering

- `timeline state --json` returns settings, revision, tracks, clips, overlays
  and `masks`. Clip rows carry `at/in/for`, `transition`, `effect`,
  `masks`, `keyframes`, `transform`, `crop`, `opacity`, `blendMode`, `volume`,
  `fade`, `audioTransition`, `speed`, `freeze`, `muted`; overlay rows carry
  `box`, `style`, `opacity`, `preset`, `src`, `animation`, `keyframes`,
  `frame`, motion/shape fields. Empty fields are omitted (compact).
- `timeline read <id>` prints one clip/overlay/track/marker in full (including
  generation, takes, clip markers).
- `timeline check` validates the source and warns about: `clip-overlap`
  (with frame count), `item-overlap`, audio transitions without a predecessor,
  restricted/missing fonts, unknown motion params, masks pointing at missing
  clips, and clips whose source resolution is below the canvas (upscaled).
- `timeline apply` is all-or-nothing: the first failing op aborts the batch;
  a batch that changes nothing is refused.
- `timeline beats --src <file>` reports BPM, confidence, beats (strength is a
  continuous 0..1 salience), downbeats, coarse `sections` (intro / build /
  drop / sustain / outro, heuristic) and `drops` times; a low-confidence
  result carries a `warning`.
- `timeline export` warns in `warnings` when the exported sound's true peak
  exceeds −1 dBTP; pass `--loudness -14` to normalise and peak-limit at
  −1 dBFS.
