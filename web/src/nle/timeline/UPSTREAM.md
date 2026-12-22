# Vendored Craft timeline preview modules

Source: `C:\Users\Ryan\code\craft-agents-oss` (Craft Agents OSS)
Upstream commit: `daf04bd5d` (2026-12-22, dev; after track-name removal)
License: same project (Craft Agents OSS)

Copied for vivat's in-page Canvas NLE preview (same compositor family as the
embedded `timeline-runtime.js`):

- `document.ts`, `overlay.ts`, `render-clips.ts`, `blend.ts`, `effects.ts`,
  `masks.ts`, `fonts.ts`, `font-coverage.ts`, `font-loader.ts`,
  `motion-component.ts`, `builtin-motion.ts`, `motion-host.ts`,
  `audio-effects.ts`, `audio-effects-web.ts`, `audio-mastering.ts`,
  `ducking.ts`, `canvas-compositor.ts`, `text-templates.ts`
- `preview/master-clock.ts`, `preview/realtime-audio-graph.ts`

Also ported (with vivat import paths and styling):
`web/src/nle/preview/{PreviewStage.tsx,frame-source.ts,geometry.ts}` from
`apps/electron/src/renderer/components/edit/preview/`.

Node-only files (`fonts-node.ts`, `probe-node.ts`) and the Craft editor UI
(`EditSurface.tsx`) are intentionally not vendored.
