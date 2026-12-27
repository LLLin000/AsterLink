# AsterLab 接入 AsterLink v1 实操指南（对接 PaperForge Desktop）

> 本指南面向 **AsterLab**（与 **AsterNous**）开发者：零依赖引入 `github.com/LLLin000/AsterLink`，**无需自建本地 HTTP 回调端口、无需解析 SSE、无需 Base64 编解码**，一条 `0600` Unix Domain Socket 即可完成双子星全部双向联动。

---

## 1. 引入依赖

```bash
go get github.com/LLLin000/AsterLink@v0.1.0
```

- 许可：**MIT**（纯 Go 标准库，零外部依赖，兼容 Go 1.24–1.27+）。

---

## 2. 建立连接与冷启动兜底

建议在 AsterLab 封装一个极薄的 `internal/paperforgebridge`（~120 行）：

```go
func ConnectPaperForge(ctx context.Context, windowID string, onInsert func(asterlink.InsertPayload) asterlink.InsertAck) (*asterlink.Session, error) {
	sess, _, _, err := asterlink.DialPaperForge(ctx, asterlink.Hello{
		App:             "asterlab",
		AppVersion:      asterlabVersion,
		WindowID:        windowID,
		PreferredFormat: "markdown",
		Capabilities:    []string{asterlink.MethodHostInsert, asterlink.TopicHostTheme, asterlink.TopicHostContext},
	})
	if err != nil {
		return nil, err // 未安装或未启动时 0 感知，静默不弹窗；用户显式点击查文献时可唤起 paperforge://summon?...
	}

	// 同条 Socket 接收 PaperForge Desktop 直插回调（零剪贴板污染）
	sess.HandleRequest(asterlink.MethodHostInsert, func(_ context.Context, _ *asterlink.Session, body json.RawMessage) (any, error) {
		var payload asterlink.InsertPayload
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, &asterlink.WireError{Code: "INVALID_INPUT", Message: err.Error()}
		}
		return onInsert(payload), nil
	})

	// 监听 PaperForge 实时状态（引文篮计数 / 抓取进度 / OCR 就绪）
	sess.OnEvent(func(_ *asterlink.Session, ev asterlink.EventEnvelope) {
		switch ev.Topic {
		case asterlink.TopicBasketUpdated:
			// 可选更新状态栏引文计数
		case asterlink.TopicOCRReady:
			// 刷新 Ctrl+Hover 预览卡缓存
		}
	})
	return sess, nil
}
```

> **零臃肿原则**：当 `~/.paperforge/companion.json` 不存在时，`DialPaperForge` 立刻返回 `os.ErrNotExist`，AsterLab 保持 **0 后台重试风暴、0 弹窗噪音**；仅当用户主动点击 `[[@cite_key]]` 或呼出文献时，才尝试重连或通过 OS 打开 `paperforge://summon?host=asterlab&cite_key=...&focus=inactive` 冷启动悬浮本。

---

## 3. 五大核心联动点清单

### 3.1 `@` / `[[@` 实时引文补全（支持 `FrameCancel` 随打字取消）
```go
// 每次敲字前先 cancel 上一次的 suggestCtx，AsterLink 自动发 FrameCancel 打断旧检索！
var resp struct {
	Items []struct {
		CiteKey      string `json:"cite_key"`
		Title        string `json:"title"`
		AuthorsShort string `json:"authors_short"`
		Year         int    `json:"year"`
		Journal      string `json:"journal"`
		Snippet      string `json:"snippet"`
	} `json:"items"`
}
err := sess.Call(suggestCtx, asterlink.MethodCiteSuggest, map[string]any{
	"q": query, "limit": 8, "mode": "auto",
}, &resp)
```

### 3.2 `Ctrl+Hover` 无头文献预览卡 & 零 Base64 原图预览
```go
// 1. 拉取结构化 6 维记忆 + 方法参数 + 拆图清单（不弹任何窗口）
var cardResp struct {
	Card json.RawMessage `json:"card"`
}
_ = sess.Call(ctx, asterlink.MethodPaperCard, map[string]string{"cite_key": key}, &cardResp)

// 2. 如需直接渲染 Figure 缩略图，零 Base64 拉原始 PNG 字节：
res, err := sess.CallWithBinary(ctx, asterlink.MethodPaperFigureBytes, map[string]string{
	"cite_key": key, "figure_id": "figure_002",
})
// res.ContentType == "image/png", res.Binary == raw PNG bytes
```

### 3.3 点击 `[[@key]]` 或 AsterNous `paper://` 证据胶囊静默翻页
```go
pin := true
_ = sess.Call(ctx, asterlink.MethodFloatSummon, asterlink.SummonRequest{
	Host: &asterlink.HostDescriptor{
		App:        "asterlab",
		WindowID:   windowID,
		Bounds:     &asterlink.Bounds{X: winX, Y: winY, W: winW, H: winH, DPIScale: scale},
		DockEdge:   "right",
		DockPolicy: "outside_or_inner",
	},
	Focus: "inactive", // 绝不抢 AsterLab 输入法光标！
	Pin:   &pin,
	Intent: &asterlink.SummonIntent{
		Tab:         "paper",
		CiteKey:     citeKey,
		Page:        page,
		ProjectHint: currentProjectName,
	},
}, nil)
```
若直接点击 AsterNous 聊天里的 `paper://doc/smith2025gel/page/4` 胶囊，直接调用 `asterlink.MethodPaperURIOpen` 即可：
```go
_ = sess.Call(ctx, asterlink.MethodPaperURIOpen, map[string]string{
	"uri":   "paper://doc/smith2025gel/page/4",
	"focus": "inactive",
}, nil)
```

### 3.4 窗口磁吸跟随（~80 ms 节流发送 `host.anchor`）
```go
_ = sess.SendEvent(asterlink.TopicHostAnchor, asterlink.AnchorEvent{
	WindowID: windowID,
	State:    "moved", // "moved" | "resized" | "minimized" | "restored" | "closed"
	Bounds:   &asterlink.Bounds{X: x, Y: y, W: w, H: h, DPIScale: scale},
})
```
> 无需担心窗口打架：用户手动拖离悬浮本后，PaperForge 侧磁吸状态机自动进入 `detached` 并静默忽略后续 `host.anchor`；若 AsterLab 意外崩溃断连，PaperForge 会经 UDS EOF 立即自动退磁收起。

### 3.5 同帧主题 & 课题上下文联动（`host.theme` + `host.context`）
```go
// AsterLab 切换「默认/暖纸/柔暖/冷灰/纯黑」或字号缩放时，悬浮本同帧同步：
_ = sess.SendEvent(asterlink.TopicHostTheme, asterlink.ThemeSyncEvent{
	Preset:      preset,      // "paper" | "warm" | "amber" | "zinc" | "darkroom"
	Dark:        dark,
	LiquidGlass: liquidGlass,
	TextScale:   textScale,
})

// 切换实验项目/文档时静默通知课题名，后台预热专属引文篮：
_ = sess.SendEvent(asterlink.TopicHostContext, asterlink.HostContextEvent{
	WindowID:    windowID,
	ProjectHint: projectName,
	FilePath:    relPath,
})
```

---

## 4. 回插载荷 `InsertPayload` 处理建议（AsterLab 侧）

收到 `host.insert` 时按 `payload.Kind` 分派：
- `"citation"` → 光标处插入 `payload.Markdown`（如 `[@smith2025gel]`）。
- `"evidence_quote"` → 插入带页码溯源的引用块（消费 `payload.Quote.En` / `Zh` / `Page` 与 `payload.Provenance.PaperURI`）。
- `"figure_card"` → 归档或引用 `payload.Figure.AbsPath` 并在图注保留 `payload.Provenance.DOI` 与 `paper://` 溯源链接。
- `"bibliography"` → 在文末或光标处插入格式化参考文献表（`payload.BibTeX` / `payload.Plain`）。
