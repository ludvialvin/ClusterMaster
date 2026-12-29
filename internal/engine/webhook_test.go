package engine

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
	"github.com/clustermaster/clustermaster/internal/notify"
)

// webhookSink menampung request webhook untuk pengujian.
type webhookSink struct {
	mu    sync.Mutex
	hits  []map[string]any
	paths []string
}

func (s *webhookSink) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var obj map[string]any
	json.Unmarshal(body, &obj)
	s.mu.Lock()
	s.hits = append(s.hits, obj)
	s.paths = append(s.paths, r.URL.Path)
	s.mu.Unlock()
	w.WriteHeader(200)
}

func (s *webhookSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hits)
}

// TestWebhookReceivesEvents memastikan event engine dikirim ke webhook.
func TestWebhookReceivesEvents(t *testing.T) {
	sink := &webhookSink{}
	srv := httptest.NewServer(http.HandlerFunc(sink.handler))
	defer srv.Close()

	e := newTestEngine(t)
	if err := e.UpdateSettings(func(st *model.Settings) {
		st.Webhook = notify.Config{
			URL: srv.URL + "/hook", Enabled: true, Format: notify.FormatGeneric,
		}
	}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	// Memicu event: deploy cluster menghasilkan event deploy.
	c := deployFor(t, e, "hook-demo", model.TypeReplication, model.TopologyAsync, "db-1")
	_ = c

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && sink.count() == 0 {
		time.Sleep(50 * time.Millisecond)
	}
	if sink.count() == 0 {
		t.Fatal("webhook tidak menerima event")
	}
}

// TestWebhookOnlyErrorFilter memastikan only_error menyaring event info.
func TestWebhookOnlyErrorFilter(t *testing.T) {
	sink := &webhookSink{}
	srv := httptest.NewServer(http.HandlerFunc(sink.handler))
	defer srv.Close()

	e := newTestEngine(t)
	_ = e.UpdateSettings(func(st *model.Settings) {
		st.Webhook = notify.Config{
			URL: srv.URL + "/hook", Enabled: true, OnlyError: true,
		}
	})

	// Event info tidak boleh dikirim.
	e.event("", "", model.SeverityInfo, "info saja")
	time.Sleep(400 * time.Millisecond)
	if sink.count() != 0 {
		t.Fatalf("event info terkirim padahal only_error: %d", sink.count())
	}

	// Event error harus dikirim.
	e.event("", "", model.SeverityError, "ada masalah")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && sink.count() == 0 {
		time.Sleep(50 * time.Millisecond)
	}
	if sink.count() == 0 {
		t.Fatal("event error tidak terkirim")
	}
}

// TestWebhookDisabled memastikan konfigurasi nonaktif tidak mengirim apa pun.
func TestWebhookDisabled(t *testing.T) {
	sink := &webhookSink{}
	srv := httptest.NewServer(http.HandlerFunc(sink.handler))
	defer srv.Close()

	e := newTestEngine(t)
	_ = e.UpdateSettings(func(st *model.Settings) {
		st.Webhook = notify.Config{URL: srv.URL, Enabled: false}
	})
	e.event("", "", model.SeverityError, "tidak dikirim")
	time.Sleep(400 * time.Millisecond)
	if sink.count() != 0 {
		t.Fatalf("webhook nonaktif tetap mengirim: %d", sink.count())
	}
}
