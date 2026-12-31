// Notifikasi keluar ke webhook (Slack/Discord-compatible dan generic JSON).
//
// Konfigurasi disimpan di settings.webhook:
//   - URL: endpoints penerima
//   - Enabled: aktif/tidak
//   - OnlyError: kirim hanya event severity error/warning
package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Format payload yang didukung.
const (
	FormatGeneric = "generic"
	FormatSlack   = "slack"
	FormatDiscord = "discord"
)

// Config adalah konfigurasi webhook.
type Config struct {
	URL       string `json:"url,omitempty"`
	Format    string `json:"format,omitempty"`
	Enabled   bool   `json:"enabled,omitempty"`
	OnlyError bool   `json:"only_error,omitempty"`
}

// Event adalah isi notifikasi.
type Event struct {
	Cluster  string    `json:"cluster,omitempty"`
	Node     string    `json:"node,omitempty"`
	Severity string    `json:"severity"`
	Message  string    `json:"message"`
	Time     time.Time `json:"time"`
}

// HasURL melaporkan apakah konfigurasi punya URL valid.
func (c Config) HasURL() bool {
	u := strings.TrimSpace(c.URL)
	return u != "" && (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://"))
}

// ShouldSend memutuskan apakah event ini perlu dikirim.
func (c Config) ShouldSend(severity string) bool {
	if !c.Enabled || !c.HasURL() {
		return false
	}
	if c.OnlyError {
		return severity == "error" || severity == "warning"
	}
	return true
}

// Payload membangun badan JSON sesuai format konfigurasi.
func (c Config) Payload(ev Event) ([]byte, error) {
	format := strings.ToLower(strings.TrimSpace(c.Format))
	if format == "" {
		format = FormatGeneric
	}
	// Sebagian layanan menuntut URL tertentu; format tetap ditentukan config.
	text := fmt.Sprintf("[%s] %s", strings.ToUpper(ev.Severity), ev.Message)
	if ev.Cluster != "" {
		text += " (cluster " + ev.Cluster + ")"
	}
	if ev.Node != "" {
		text += " · node " + ev.Node
	}
	switch format {
	case FormatSlack:
		return json.Marshal(map[string]any{"text": text})
	case FormatDiscord:
		return json.Marshal(map[string]any{"content": text})
	default:
		return json.Marshal(map[string]any{
			"severity": ev.Severity, "message": ev.Message,
			"cluster": ev.Cluster, "node": ev.Node, "time": ev.Time,
		})
	}
}

// Client mengirim notifikasi.
type Client struct {
	HTTPClient *http.Client
}

// NewClient membuat client dengan timeout default 10 detik.
func NewClient() *Client {
	return &Client{HTTPClient: &http.Client{Timeout: 10 * time.Second}}
}

// Send mengirim event ke webhook. Mengembalikan error bila pengiriman gagal
// atau penerima membalas status non-2xx.
func (cl *Client) Send(cfg Config, ev Event) error {
	if !cfg.ShouldSend(ev.Severity) {
		return nil
	}
	payload, err := cfg.Payload(ev)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimSpace(cfg.URL), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ClusterMaster-Notifier")

	httpClient := cl.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	var resp *http.Response
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		resp, lastErr = httpClient.Do(req)
		if lastErr == nil && resp.StatusCode < 300 {
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("webhook status %d", resp.StatusCode)
		}
		if attempt < 2 {
			time.Sleep(time.Duration(1<<attempt) * 250 * time.Millisecond)
		}
	}
	if lastErr != nil {
		return lastErr
	}
	if resp == nil {
		return fmt.Errorf("webhook tidak merespons")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("webhook membalas %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}
