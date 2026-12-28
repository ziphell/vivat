# 0022 — XML source format for story documents (`script.xml` / `ip.xml`)

Status: **implemented (2026-12-25)** — supersedes the JSON encoding choice of 0016/0018.
The document model, ops/CAS, checks, exports, projection, devices and MCP tool are
unchanged; only the on-disk source encoding changes.

## Context

- 0016/0018 stored `script-source@1` / `ip-source@1` as JSON (`script.json`,
  `ip.json`). Feedback: XML fits this document family better — attributes live on the
  hierarchy element itself (`<scene id="sc1" location="茶楼">`, `<beat role="turn"
  covers="e1">`), closing tags name what they close (self-describing), and line-based
  diffs stay small; it is also the same family as TLML's XML source.
- The Go model, ops, CAS, checks, exports and MCP payloads are independent of the file
  encoding, so switching the serializer is contained.

## Decision

1. **Source files are XML.**
   - `script.xml` (`script-source@1`): root
     `<script version="1" name form revision ip omits adds>`; children
     `<character id name goal voice notes/>`, `<fact id public>text</fact>`,
     `<knowledge character fact at via belief/>`, `<scene id intExt location timeOfDay
     pov storyTime characters notes>`; inside a scene `<beat id role summary device
     payoff tags covers>`, inside a beat block elements named by kind:
     `<prose|action|dialogue|shot|transition|note id mentions reveals …>text</…>` with
     kind-specific attributes (`dialogue`: character, parenthetical; `shot`: framing,
     movement, durationSec, ref).
   - `ip.xml` (`ip-source@1`): root `<kernel version="1" name revision>`; children
     `<character …/>`, `<fact …>text</fact>`, `<event id title storyTime characters
     requires variant>summary</event>`.
2. **Serialization rules** (deterministic `PrintXML` / `PrintKernelXML`):
   - XML declaration on the first line, two-space indentation, trailing newline;
   - attribute order is fixed by the struct order; lists are comma-separated
     attributes (`characters`, `tags`, `covers`, `omits`, `adds`, `mentions`, `reveals`,
     `requires`) — ids must not contain commas;
   - booleans print only when true (`public="true"`, `variant="true"`); numbers print
     minimally (`durationSec="1.5"`); empty elements are self-closing;
   - text stays element content: single-line blocks print inline, multiline text keeps
     its newlines verbatim (only `& < >` escaped); parsed text is whitespace-trimmed at
     the ends;
   - attribute escaping escapes `& < > "` and encodes newline / CR / tab as character
     references so every attribute stays on one line (field values with newlines survive
     round trips).
3. **Strict parsing:** root element must match (`<script>` / `<kernel>`); unknown
   elements and unknown attributes are errors naming the element; container elements
   reject stray text; bad booleans/ints/numbers report the element context; XML syntax
   errors come from `encoding/xml`. `Validate` is unchanged and still runs on every
   load/apply.
4. **No legacy JSON compatibility:** only XML source files are read (`script.xml` /
   `ip.xml`). A stale `script.json` / `ip.json` is not loaded — there is no JSON
   fallback decoder and no directory or kernel-sibling probing of old file names.
   JSON tags remain only for in-memory deep copies (ops batch) and MCP payloads.
5. **CLI/MCP/toolbox/SKILL/ADRs** refer to `script.xml` / `ip.xml`; `script` and `ip`
   resolvers and create paths use the new default names.

## Verification

- `internal/story/xml_test.go`: full document round trip with attributes, CSV lists,
  knowledge beliefs, anchoring fields, dialogue/shot/action/prose/transition/note blocks,
  multiline text and special characters (`& < > "`, newline in attribute); escaped
  attribute newline keeps elements on one line; deterministic byte-for-byte reprint;
  kernel round trip (events with requires/characters/variant/summary, special chars);
  parse-error table (wrong root, unknown element/attribute, bad boolean/version/number,
  unknown block, kind-specific attribute on the wrong block, unclosed XML, container
  text).
- Existing `internal/story`, `internal/cli` (`TestStory*`) and `internal/mcp`
  (`TestStory*`) tests pass against XML files; `go test ./...`.
