package asterlink

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	orig := Frame{
		Type:     FrameBinary,
		Flags:    FlagEndOfStream,
		StreamID: 42,
		Payload:  []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a},
	}
	if err := WriteFrame(&buf, orig); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	got, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if got.Version != WireVersion || got.Type != orig.Type || got.Flags != orig.Flags || got.StreamID != orig.StreamID || !bytes.Equal(got.Payload, orig.Payload) {
		t.Fatalf("frame mismatch: got=%+v want=%+v", got, orig)
	}
}

func TestParsePaperURI(t *testing.T) {
	u1, err := ParsePaperURI("paper://doc/smith2025gel/page/4")
	if err != nil || u1.Kind != PaperURIPage || u1.CiteKey != "smith2025gel" || u1.Page != 4 {
		t.Fatalf("unexpected page URI: %+v err=%v", u1, err)
	}
	u2, err := ParsePaperURI("paper://doc/smith2025gel/figures/figure_002")
	if err != nil || u2.Kind != PaperURIFigures || u2.FigureID != "figure_002" {
		t.Fatalf("unexpected figure URI: %+v err=%v", u2, err)
	}
	u3, err := ParsePaperURI("paper://search?q=MRSA+biofilm&limit=5")
	if err != nil || u3.Kind != PaperURISearch || u3.Query != "MRSA biofilm" || u3.Limit != 5 {
		t.Fatalf("unexpected search URI: %+v err=%v", u3, err)
	}
}

func TestDiscoveryDialFullDuplexBinaryAndCancel(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "asterlink.sock")
	hsPath := filepath.Join(dir, "companion.json")
	tok, err := GenerateBootToken()
	if err != nil {
		t.Fatal(err)
	}

	themeCh := make(chan ThemeSyncEvent, 1)
	cancelObserved := make(chan struct{}, 1)

	srv, err := Listen(ServerOptions{
		SocketPath:    sock,
		Token:         tok,
		ServerVersion: "0.1.0",
		Capabilities:  []string{"asterlink.v1", MethodFloatSummon, MethodPaperFigureBytes, MethodHostInsert},
		InitialState:  func() any { return map[string]any{"float_state": "hidden"} },
	})
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer srv.Close()

	if err := WriteDiscoveryAtomically(hsPath, DiscoveryHandshake{
		ProtocolVersion: "1.0",
		AppVersion:      "0.1.0",
		PID:             os.Getpid(),
		StartedAt:       time.Now().UTC(),
		NativeIPC:       &NativeIPCInfo{Protocol: ProtocolName, Transport: "unix", Address: sock},
		Token:           tok,
		URIScheme:       "paperforge://",
		Capabilities:    []string{"asterlink.v1"},
	}); err != nil {
		t.Fatalf("WriteDiscoveryAtomically: %v", err)
	}
	defer RemoveDiscoveryIfOwned(hsPath, os.Getpid(), tok)

	rawPNG := []byte{0x89, 'P', 'N', 'G', 1, 2, 3, 4}
	srv.HandleRequest(MethodPaperFigureBytes, func(_ context.Context, _ *Session, _ json.RawMessage) (any, error) {
		return &BinaryResponse{
			Meta:        map[string]any{"figure_id": "figure_002", "page": 4},
			ContentType: "image/png",
			Data:        rawPNG,
		}, nil
	})
	srv.HandleRequest("cite.slow", func(ctx context.Context, _ *Session, _ json.RawMessage) (any, error) {
		<-ctx.Done()
		cancelObserved <- struct{}{}
		return nil, ctx.Err()
	})
	srv.OnEvent(func(_ *Session, ev EventEnvelope) {
		if ev.Topic == TopicHostTheme {
			var ts ThemeSyncEvent
			if json.Unmarshal(ev.Body, &ts) == nil {
				themeCh <- ts
			}
		}
	})

	// Unauthorized token rejected.
	ctx := context.Background()
	if _, _, err := Dial(ctx, sock, Hello{App: "rogue", Token: "bad"}); err == nil {
		t.Fatal("expected handshake failure for invalid token")
	}

	// Dial via discovery file (zero manual token/socket extraction!).
	client, ack, hs, err := DialFromDiscovery(ctx, hsPath, Hello{
		App:             "asterlab",
		AppVersion:      "0.2.0",
		WindowID:        "asterlab-main-1",
		PreferredFormat: "markdown",
	})
	if err != nil {
		t.Fatalf("DialFromDiscovery: %v", err)
	}
	defer client.Close()
	if !ack.Ok || hs.Token != tok {
		t.Fatalf("unexpected ack=%+v hs=%+v", ack, hs)
	}

	// Symmetric host.insert handler on the SAME live socket.
	client.HandleRequest(MethodHostInsert, func(_ context.Context, _ *Session, body json.RawMessage) (any, error) {
		var p InsertPayload
		_ = json.Unmarshal(body, &p)
		return InsertAck{Inserted: true, TargetFile: "HydroGel-AB.asterml", Line: 42}, nil
	})

	// 1. Zero-Base64 FrameBinary RPC.
	res, err := client.CallWithBinary(ctx, MethodPaperFigureBytes, map[string]string{"figure_id": "figure_002"})
	if err != nil || res.ContentType != "image/png" || !bytes.Equal(res.Binary, rawPNG) {
		t.Fatalf("binary rpc failed: res=%+v err=%v", res, err)
	}

	// 2. Reverse host.insert RPC over the same socket.
	peer := srv.PeerByWindow("asterlab-main-1", "asterlab")
	var insertAck InsertAck
	if err := peer.Call(ctx, MethodHostInsert, InsertPayload{Kind: "citation", CiteKey: "smith2025gel", Markdown: "[@smith2025gel]"}, &insertAck); err != nil {
		t.Fatalf("host.insert failed: %v", err)
	}
	if !insertAck.Inserted || insertAck.Line != 42 {
		t.Fatalf("unexpected insert ack: %+v", insertAck)
	}

	// 3. Synchronized theme event.
	if err := client.SendEvent(TopicHostTheme, ThemeSyncEvent{Preset: "darkroom", Dark: true, TextScale: 1.1}); err != nil {
		t.Fatalf("SendEvent host.theme: %v", err)
	}
	select {
	case ts := <-themeCh:
		if ts.Preset != "darkroom" || !ts.Dark {
			t.Fatalf("unexpected theme event: %+v", ts)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for host.theme")
	}

	// 4. Instant per-request FrameCancel.
	cctx, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()
	if err := client.Call(cctx, "cite.slow", nil, nil); err == nil {
		t.Fatal("expected cancellation error")
	}
	select {
	case <-cancelObserved:
	case <-time.After(time.Second):
		t.Fatal("server did not observe FrameCancel")
	}
}
