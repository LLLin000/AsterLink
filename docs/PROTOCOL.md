# AsterLink v1 (`ALNK`) Wire Protocol Specification

## 1. Transport & Security

- **Transport**: OS-native Unix Domain Socket (`AF_UNIX`, `SOCK_STREAM`).
  - Supported natively via Go stdlib `net.Listen("unix", path)` / `net.Dial("unix", path)` on **macOS, Linux, and Windows 10 (build 17063+) / Windows 11**.
  - Default PaperForge Desktop path: `~/.paperforge/run/asterlink.sock`.
  - Directory permissions `0700`, socket permissions `0600`.
- **Discovery**: `~/.paperforge/companion.json` (atomic temp + `fsync` + `0600` + `rename`) advertises `native_ipc: { protocol: "asterlink/1", transport: "unix", address: "..." }` and the per-boot 256-bit random session `token`.
- **Authentication**: First frame on every connection MUST be `FrameHello` carrying `token`, verified by the server using constant-time comparison (`crypto/subtle.ConstantTimeCompare`). Invalid or missing tokens receive `FrameHelloAck{ok: false}` and immediate disconnect.

---

## 2. Binary Frame Layout (16-Byte Fixed Big-Endian Header)

```text
 0                   1                   2                   3
 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|    'A'    |    'L'    |    'N'    |    'K'    |  Magic (4B)   |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
| Version=1 | FrameType |         Flags         |  Meta  (4B)   |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                         StreamID (uint32)                     |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                       PayloadLen (uint32)                     |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                       Payload Bytes ...                       |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
```

- `MaxPayloadBytes`: `16 MiB` (`16 << 20`).
- `Flags`:
  - `0x0001` (`FlagEndOfStream`): final `FrameBinary` chunk for `StreamID`.
  - `0x0002` (`FlagError`): `FrameResponse` / `FrameHelloAck` carries an error.

| Code | Constant | Direction | Payload |
|---|---|---|---|
| `0x01` | `FrameHello` | Client → Server | JSON `Hello` |
| `0x02` | `FrameHelloAck` | Server → Client | JSON `HelloAck` |
| `0x03` | `FrameRequest` | Symmetric | JSON `RequestEnvelope { method, body }` (`StreamID > 0`) |
| `0x04` | `FrameResponse` | Symmetric | JSON `ResponseEnvelope { ok, body, error?, has_binary?, content_type?, binary_bytes? }` |
| `0x05` | `FrameEvent` | Symmetric | JSON `EventEnvelope { topic, seq, body }` (`StreamID == 0`) |
| `0x06` | `FrameBinary` | Symmetric | Raw bytes correlated to preceding `FrameResponse(has_binary=true)` by `StreamID` |
| `0x07` | `FrameCancel` | Symmetric | Empty payload; immediately cancels remote handler context for `StreamID` |
| `0x08` | `FramePing` | Symmetric | Optional opaque payload |
| `0x09` | `FramePong` | Symmetric | Echoes `FramePing` |

---

## 3. Standard Methods & Events

### Host → PaperForge Desktop (`FrameRequest`)
- `float.summon` (`SummonRequest`) — summon / dock / silent flip (`focus: "inactive"` never steals keyboard focus)
- `float.hide` — hide floating notebook to tray
- `float.expand` (`ExpandRequest`) — hand off active paper/page/figure to Main Studio
- `cite.suggest` (`{ q, limit, mode }`) — `< 20 ms` fuzzy + hybrid semantic completion (cancellable via `FrameCancel`)
- `paper.card` (`{ cite_key }`) — headless 6D summary, method parameters, figures, BibTeX
- `paper.figure_bytes` (`{ cite_key, figure_id }`) — returns JSON `PaperFigure` metadata + raw PNG/WebP via `FrameBinary`
- `paper.uri.open` (`{ uri, focus? }`) — parses and routes any `paper://...` URI

### PaperForge Desktop → Host (`FrameRequest` on the same live socket)
- `host.insert` (`InsertPayload` → `InsertAck`) — inserts citation, bilingual quote, figure card, method snippet, or bibliography directly at host cursor
- `host.focus_return` — smoothly returns keyboard focus to host window after insertion

### Bidirectional Real-Time Events (`FrameEvent`)
- **Host → PaperForge**: `host.anchor` (`AnchorEvent`), `host.theme` (`ThemeSyncEvent`), `host.context` (`HostContextEvent`)
- **PaperForge → Host**: `paper.focused`, `basket.updated`, `fetch.progress`, `ocr.ready`, `float.state`
