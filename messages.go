package asterlink

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Standard AsterLink v1 RPC method names.
const (
	// Host -> PaperForge Desktop RPCs
	MethodFloatSummon      = "float.summon"
	MethodFloatHide        = "float.hide"
	MethodFloatExpand      = "float.expand"
	MethodCiteSuggest      = "cite.suggest"
	MethodPaperCard        = "paper.card"
	MethodPaperFigureBytes = "paper.figure_bytes"
	MethodPaperURIOpen     = "paper.uri.open"

	// PaperForge Desktop -> Host symmetric RPCs (same live socket, zero reverse HTTP port)
	MethodHostInsert      = "host.insert"
	MethodHostFocusReturn = "host.focus_return"
)

// Standard AsterLink v1 bidirectional FrameEvent topics.
const (
	// Host -> PaperForge Desktop events
	TopicHostAnchor  = "host.anchor"
	TopicHostTheme   = "host.theme"
	TopicHostContext = "host.context"

	// PaperForge Desktop -> Host events
	TopicPaperFocused  = "paper.focused"
	TopicBasketUpdated = "basket.updated"
	TopicFetchProgress = "fetch.progress"
	TopicOCRReady      = "ocr.ready"
	TopicFloatState    = "float.state"
)

// Bounds describes a desktop window rectangle in logical/screen coordinates.
type Bounds struct {
	X        int     `json:"x"`
	Y        int     `json:"y"`
	W        int     `json:"w"`
	H        int     `json:"h"`
	DPIScale float64 `json:"dpi_scale,omitempty"`
}

// ThemeSyncEvent keeps AsterLab and PaperForge Desktop visually synchronized on the same frame.
type ThemeSyncEvent struct {
	Preset      string  `json:"preset"` // "paper" | "warm" | "amber" | "zinc" | "darkroom"
	Dark        bool    `json:"dark"`
	LiquidGlass bool    `json:"liquid_glass"`
	TextScale   float32 `json:"text_scale,omitempty"`
}

// HostContextEvent lets AsterLab stream active project / hovered citation context
// so PaperForge prewarms the matching Citation Basket & Active Paper Card in RAM.
type HostContextEvent struct {
	WindowID    string `json:"window_id,omitempty"`
	ProjectHint string `json:"project_hint,omitempty"`
	CiteKey     string `json:"cite_key,omitempty"`
	FilePath    string `json:"file_path,omitempty"`
}

// AnchorEvent notifies PaperForge Desktop of host window move/resize/minimize/restore/close.
type AnchorEvent struct {
	WindowID string  `json:"window_id"`
	State    string  `json:"state"` // "moved" | "resized" | "minimized" | "restored" | "closed"
	Bounds   *Bounds `json:"bounds,omitempty"`
}

// HostDescriptor identifies the calling host window and preferred docking geometry.
type HostDescriptor struct {
	App        string  `json:"app,omitempty"`
	WindowID   string  `json:"window_id,omitempty"`
	Bounds     *Bounds `json:"bounds,omitempty"`
	DockEdge   string  `json:"dock_edge,omitempty"`   // "right" | "left" | "cursor" | "last"
	DockPolicy string  `json:"dock_policy,omitempty"` // "outside_or_inner" | "outside_only" | "inner_only"
}

// SummonIntent tells the floating notebook which tab, paper, page, figure, or query to show.
type SummonIntent struct {
	Tab         string `json:"tab,omitempty"` // "search" | "paper" | "basket"
	CiteKey     string `json:"cite_key,omitempty"`
	Page        int    `json:"page,omitempty"`
	FigureID    string `json:"figure_id,omitempty"`
	Query       string `json:"query,omitempty"`
	ProjectHint string `json:"project_hint,omitempty"`
}

// SummonRequest is the standard payload for `float.summon`.
type SummonRequest struct {
	Host   *HostDescriptor `json:"host,omitempty"`
	Focus  string          `json:"focus,omitempty"` // "inactive" | "active"
	Pin    *bool           `json:"pin,omitempty"`
	Intent *SummonIntent   `json:"intent,omitempty"`
}

// ExpandRequest is the standard payload for `float.expand`.
type ExpandRequest struct {
	CiteKey     string `json:"cite_key,omitempty"`
	Page        int    `json:"page,omitempty"`
	FigureID    string `json:"figure_id,omitempty"`
	HighlightID string `json:"highlight_id,omitempty"`
}

// QuotePayload carries bilingual evidence excerpt provenance.
type QuotePayload struct {
	En      string `json:"en,omitempty"`
	Zh      string `json:"zh,omitempty"`
	Page    int    `json:"page,omitempty"`
	Section string `json:"section,omitempty"`
}

// FigurePayload carries extracted figure metadata and absolute path.
type FigurePayload struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	Caption string `json:"caption,omitempty"`
	AbsPath string `json:"abs_path,omitempty"`
}

// ProvenancePayload carries verifiable academic source identifiers.
type ProvenancePayload struct {
	DOI      string `json:"doi,omitempty"`
	PaperURI string `json:"paper_uri,omitempty"`
}

// InsertPayload is the unified structure delivered over `host.insert`.
type InsertPayload struct {
	Kind            string             `json:"kind"` // "citation" | "evidence_quote" | "figure_card" | "method_snippet" | "bibliography"
	CiteKey         string             `json:"cite_key"`
	PreferredFormat string             `json:"preferred_format,omitempty"` // "markdown" | "latex" | "bibtex" | "rtf" | "plain"
	Markdown        string             `json:"markdown,omitempty"`
	LaTeX           string             `json:"latex,omitempty"`
	Plain           string             `json:"plain,omitempty"`
	BibTeX          string             `json:"bibtex,omitempty"`
	Quote           *QuotePayload      `json:"quote,omitempty"`
	Figure          *FigurePayload     `json:"figure,omitempty"`
	Provenance      *ProvenancePayload `json:"provenance,omitempty"`
}

// InsertAck is returned by the host's `host.insert` handler.
type InsertAck struct {
	Inserted   bool   `json:"inserted"`
	TargetFile string `json:"target_file,omitempty"`
	Line       int    `json:"line,omitempty"`
}

// PaperURIKind classifies parsed `paper://` URIs shared across humans and AsterNous.
type PaperURIKind string

const (
	PaperURISearch  PaperURIKind = "search"
	PaperURIDoc     PaperURIKind = "doc"
	PaperURISummary PaperURIKind = "summary"
	PaperURIPage    PaperURIKind = "page"
	PaperURIFigures PaperURIKind = "figures"
	PaperURIBibTeX  PaperURIKind = "bibtex"
)

// PaperURI is the parsed representation of unified `paper://` URIs.
type PaperURI struct {
	Kind     PaperURIKind `json:"kind"`
	CiteKey  string       `json:"cite_key,omitempty"`
	Page     int          `json:"page,omitempty"`
	FigureID string       `json:"figure_id,omitempty"`
	Query    string       `json:"query,omitempty"`
	Mode     string       `json:"mode,omitempty"`
	Limit    int          `json:"limit,omitempty"`
}

// ParsePaperURI parses and validates a `paper://` URI string.
func ParsePaperURI(raw string) (PaperURI, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return PaperURI{}, fmt.Errorf("invalid paper uri: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "paper") {
		return PaperURI{}, fmt.Errorf("expected paper:// scheme, got %q", u.Scheme)
	}
	host := strings.ToLower(strings.TrimSpace(u.Host))
	switch host {
	case "search":
		q := u.Query()
		res := PaperURI{
			Kind:  PaperURISearch,
			Query: strings.TrimSpace(q.Get("q")),
			Mode:  strings.ToLower(strings.TrimSpace(q.Get("mode"))),
		}
		if res.Mode == "" {
			res.Mode = "hybrid"
		}
		if limStr := strings.TrimSpace(q.Get("limit")); limStr != "" {
			if n, convErr := strconv.Atoi(limStr); convErr == nil && n > 0 {
				res.Limit = n
			}
		}
		if res.Limit == 0 {
			res.Limit = 8
		}
		return res, nil
	case "doc":
		trimmed := strings.Trim(u.Path, "/")
		if trimmed == "" {
			return PaperURI{}, fmt.Errorf("paper://doc URI missing cite_key")
		}
		segs := strings.Split(trimmed, "/")
		citeKey := strings.TrimSpace(segs[0])
		if citeKey == "" {
			return PaperURI{}, fmt.Errorf("paper://doc URI missing cite_key")
		}
		if len(segs) == 1 {
			return PaperURI{Kind: PaperURIDoc, CiteKey: citeKey}, nil
		}
		switch strings.ToLower(segs[1]) {
		case "summary":
			return PaperURI{Kind: PaperURISummary, CiteKey: citeKey}, nil
		case "bibtex":
			return PaperURI{Kind: PaperURIBibTeX, CiteKey: citeKey}, nil
		case "figures":
			figID := ""
			if len(segs) >= 3 {
				figID = strings.TrimSpace(segs[2])
			}
			return PaperURI{Kind: PaperURIFigures, CiteKey: citeKey, FigureID: figID}, nil
		case "page":
			if len(segs) < 3 {
				return PaperURI{}, fmt.Errorf("paper://doc/%s/page requires page number", citeKey)
			}
			p, convErr := strconv.Atoi(strings.TrimSpace(segs[2]))
			if convErr != nil || p < 1 {
				return PaperURI{}, fmt.Errorf("invalid page number %q", segs[2])
			}
			return PaperURI{Kind: PaperURIPage, CiteKey: citeKey, Page: p}, nil
		default:
			return PaperURI{}, fmt.Errorf("unsupported paper://doc subresource %q", segs[1])
		}
	default:
		return PaperURI{}, fmt.Errorf("unsupported paper:// target %q", host)
	}
}
