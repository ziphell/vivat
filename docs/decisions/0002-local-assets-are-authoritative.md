# 0002 — The local asset library is the authority

Status: accepted (2026-12-19); refined by [0012](0012-file-organization-and-the-asset-library.md) (the asset library is authoritative for **library assets**, not for every file a tool touches) and [0013](0013-tasks-resources-assets.md) (tasks / resources / assets dimensions)

## Decision

The local content-addressed asset store (`$VIVAT_HOME/assets`) is the single
source of truth for every piece of media vivat knows about. Everything else —
provider URLs, timeline renders, and the object-storage copies materialized for
public-URL protocols — is derived, disposable and re-creatable.

Consequences:

- Generated results and imported files are stored locally first; an asset id
  (`asset_<sha256[:16]>`) is what agents pass around (`asset:<id>`), never URLs or bytes.
- Object storage is **only** written on demand (`internal/materialize`), for
  protocols that declare `requiresPublicMediaURLs`, and only for inline references.
  Bucket objects are content-addressed (`<pathPrefix>/viv/<sha[2]>/<sha><ext>`) and
  expire after `storage.oss.objectTtl` (default 7d): an expired entry is re-uploaded on
  next use, and `vivat storage gc` deletes expired objects best-effort. Deleting every
  bucket object at any time loses nothing: the next request re-materializes from the
  local library.
- A bucket lifecycle rule on `<pathPrefix>/viv/` is recommended as a backstop for
  objects whose delete failed (for example a key without delete permission).
- MCP never ships bytes to an agent: tool results carry references — asset ids,
  `file://` paths via `resource_link`, and metadata — and nothing else.
