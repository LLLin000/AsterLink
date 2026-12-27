# AsterLink

> **Zero-dependency native binary-framed full-duplex IPC protocol (`ALNK` v1 over `0600` Unix Domain Sockets) for AsterLab, PaperForge Desktop, AsterNous, and AsterSuite.**
>
> MIT License ([LICENSE](LICENSE)) · Go standard library only (`go 1.24+`)

## Why AsterLink?

When multiple native desktop apps belong to the same research workbench suite (e.g. **AsterLab** + **PaperForge Desktop** + **AsterNous**), gluing them together with half-duplex HTTP + separate SSE + reverse localhost callback servers wastes ports, risks firewall prompts, bloats figures with Base64 (+33%), and complicates disconnect cleanup.

**AsterLink v1** replaces all of that with **one persistent, authenticated, multiplexed, full-duplex native socket**:

- **OS-native `0600` Unix Domain Socket** (`~/.paperforge/run/asterlink.sock`) — native on macOS, Linux, and Windows 10 (1803+) / Windows 11 via Go stdlib `net` with zero CGo, zero TCP port contention, and kernel-enforced same-user ACL.
- **16-byte fixed big-endian binary header (`ALNK`)** — `< 0.3 ms` local RTT.
- **True symmetric full-duplex RPC** — AsterLab calls `float.summon` / `cite.suggest` / `paper.card` on PaperForge, and PaperForge pushes `host.insert` **back over the exact same socket** (zero reverse HTTP server in AsterLab!).
- **Zero-Base64 binary streaming (`FrameBinary`)** — stream raw PNG/WebP extracted figures and tiles directly in binary frames.
- **Instant per-request cancellation (`FrameCancel`)** — cancelling a `context.Context` cancels the remote handler immediately (essential for live `@cite` typeahead).
- **Real-time bidirectional events (`FrameEvent`)** — same-frame theme synchronization (`host.theme`), live window magnetic docking (`host.anchor`), cursor context prewarming (`host.context`), and live PaperForge status updates (`paper.focused`, `basket.updated`, `fetch.progress`, `ocr.ready`).

---

## Install

```bash
go get github.com/LLLin000/AsterLink@v0.1.0
```

---

## 5-Line Quick Start (AsterLab / Native Client)

```go
sess, ack, _, err := asterlink.DialPaperForge(ctx, asterlink.Hello{
	App:             "asterlab",
	WindowID:        "asterlab-main-1",
	PreferredFormat: "markdown",
})
// 1. Receive direct cursor insertions on the SAME socket (zero reverse HTTP server!)
sess.HandleRequest(asterlink.MethodHostInsert, func(ctx context.Context, _ *asterlink.Session, body json.RawMessage) (any, error) {
	var p asterlink.InsertPayload
	_ = json.Unmarshal(body, &p)
	insertAtEditorCursor(p)
	return asterlink.InsertAck{Inserted: true}, nil
})
// 2. Sync theme changes on the exact same frame
_ = sess.SendEvent(asterlink.TopicHostTheme, asterlink.ThemeSyncEvent{Preset: "darkroom", Dark: true})
// 3. Fetch raw PNG bytes for Ctrl+Hover figure preview (zero Base64!)
res, _ := sess.CallWithBinary(ctx, asterlink.MethodPaperFigureBytes, map[string]string{
	"cite_key": "smith2025gel", "figure_id": "figure_002",
})
```

---

## Documentation

- **[docs/PROTOCOL.md](docs/PROTOCOL.md)** — Complete `ALNK` v1 binary framing, authentication, RPC methods, event topics, and `paper://` URI grammar.
- **[docs/ASTERLAB-INTEGRATION-GUIDE.md](docs/ASTERLAB-INTEGRATION-GUIDE.md)** — Ready-to-implement step-by-step guide for connecting **AsterLab** and **AsterNous** to **PaperForge Desktop**.
