package asterlink

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NativeIPCInfo advertises the OS-native AsterLink v1 Unix Domain Socket endpoint.
type NativeIPCInfo struct {
	Protocol  string `json:"protocol"`  // "asterlink/1"
	Transport string `json:"transport"` // "unix"
	Address   string `json:"address"`   // e.g. ~/.paperforge/run/asterlink.sock
}

// DiscoveryHandshake mirrors ~/.paperforge/companion.json so any AsterSuite peer
// (such as AsterLab or AsterNous) can discover and dial PaperForge Desktop natively
// with zero manual parsing.
type DiscoveryHandshake struct {
	ProtocolVersion string         `json:"protocol_version"`
	AppVersion      string         `json:"app_version,omitempty"`
	PID             int            `json:"pid"`
	StartedAt       time.Time      `json:"started_at"`
	NativeIPC       *NativeIPCInfo `json:"native_ipc,omitempty"`
	HTTPAddr        string         `json:"http_addr,omitempty"`
	MCPHTTPAddr     string         `json:"mcp_http_addr,omitempty"`
	Token           string         `json:"token"`
	URIScheme       string         `json:"uri_scheme"`
	Capabilities    []string       `json:"capabilities"`
}

// DefaultPaperForgeHandshakePath returns ~/.paperforge/companion.json.
func DefaultPaperForgeHandshakePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("asterlink resolve home dir: %w", err)
	}
	return filepath.Join(home, ".paperforge", "companion.json"), nil
}

// DefaultPaperForgeSocketPath returns ~/.paperforge/run/asterlink.sock.
func DefaultPaperForgeSocketPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("asterlink resolve home dir: %w", err)
	}
	return filepath.Join(home, ".paperforge", "run", "asterlink.sock"), nil
}

// GenerateBootToken produces a cryptographically random 256-bit per-boot session token.
func GenerateBootToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("asterlink generate token: %w", err)
	}
	return "pf_boot_" + hex.EncodeToString(raw[:]), nil
}

// ReadDiscovery reads and parses a companion discovery JSON file.
func ReadDiscovery(path string) (DiscoveryHandshake, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return DiscoveryHandshake{}, err
	}
	var hs DiscoveryHandshake
	if err := json.Unmarshal(raw, &hs); err != nil {
		return DiscoveryHandshake{}, fmt.Errorf("asterlink parse discovery: %w", err)
	}
	return hs, nil
}

// WriteDiscoveryAtomically writes hs to path with 0600 permissions via temp + fsync + rename.
func WriteDiscoveryAtomically(path string, hs DiscoveryHandshake) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("asterlink mkdir discovery dir: %w", err)
	}
	data, err := json.MarshalIndent(hs, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".asterlink-discovery-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// RemoveDiscoveryIfOwned removes path only when PID and Token match the owning instance.
func RemoveDiscoveryIfOwned(path string, expectedPID int, expectedToken string) error {
	hs, err := ReadDiscovery(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if hs.PID != expectedPID || hs.Token != expectedToken {
		return nil
	}
	return os.Remove(path)
}

// DialFromDiscovery reads handshakePath (e.g. ~/.paperforge/companion.json), extracts
// the native_ipc Unix Domain Socket & session token, and connects via AsterLink v1.
func DialFromDiscovery(ctx context.Context, handshakePath string, hello Hello) (*Session, HelloAck, DiscoveryHandshake, error) {
	hs, err := ReadDiscovery(handshakePath)
	if err != nil {
		return nil, HelloAck{}, DiscoveryHandshake{}, err
	}
	if hs.NativeIPC == nil || strings.TrimSpace(hs.NativeIPC.Address) == "" {
		return nil, HelloAck{}, hs, errors.New("asterlink: discovery file does not advertise native_ipc address")
	}
	if hs.NativeIPC.Protocol != "" && hs.NativeIPC.Protocol != ProtocolName {
		return nil, HelloAck{}, hs, fmt.Errorf("asterlink: unsupported native_ipc protocol %q", hs.NativeIPC.Protocol)
	}
	if hello.Token == "" {
		hello.Token = hs.Token
	}
	sess, ack, err := Dial(ctx, hs.NativeIPC.Address, hello)
	if err != nil {
		return nil, ack, hs, err
	}
	return sess, ack, hs, nil
}

// DialPaperForge connects directly to the running local PaperForge Desktop instance
// using ~/.paperforge/companion.json.
func DialPaperForge(ctx context.Context, hello Hello) (*Session, HelloAck, DiscoveryHandshake, error) {
	path, err := DefaultPaperForgeHandshakePath()
	if err != nil {
		return nil, HelloAck{}, DiscoveryHandshake{}, err
	}
	return DialFromDiscovery(ctx, path, hello)
}
