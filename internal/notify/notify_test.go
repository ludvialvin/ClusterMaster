package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHasURL(t *testing.T) {
	cases := map[string]bool{
		"":                         false,
		"   ":                      false,
		"http://example.com/hook":  true,
		"https://example.com/hook": true,
		"ftp://example.com/hook":   false,
		"example.com/hook":         false,
	}
	for url, want := range cases {
		if got := (Config{URL: url}).HasURL(); got != want {
			t.Errorf("HasURL(%q)=%v, ingin %v", url, got, want)
		}
	}
}

func TestShouldSend(t *testing.T) {
	ev := Event{Severity: "info"}
	// nonaktif
	if (Config{URL: "https://x.test/h"}).ShouldSend("error") {
		t.Error("nonaktif seharusnya tidak mengirim")
	}
	// aktif tanpa url
	if (Config{Enabled: true}).ShouldSend("error") {
		t.Error("tanpa URL seharusnya tidak mengirim")
	}
	// aktif, semua severity
	c := Config{Enabled: true, URL: "https://x.test/h"}
	if !c.ShouldSend("info") || !c.ShouldSend("error") {
		t.Error("aktif seharusnya mengirim semua severity")
	}
	// only error
	c.OnlyError = true
	if c.ShouldSend("info") {
		t.Error("only_error seharusnya tidak mengirim info")
	}
	if !c.ShouldSend("error") || !c.ShouldSend("warning") {
		t.Error("only_error seharusnya mengirim error/warning")
	}
	_ = ev
}

func TestPayloadFormats(t *testing.T) {
	ev := Event{Severity: "error", Message: "cluster mati", Cluster: "prod", Node: "db-1", Time: time.Now()}

	slack, err := Config{Format: FormatSlack}.Payload(ev)
	if err != nil {
		t.Fatal(err)
	}
	var slackObj map[string]any
	json.Unmarshal(slack, &slackObj)
	if _, ok := slackObj["text"]; !ok {
		t.Errorf("payload slack tanpa field text: %s", slack)
	}

	discord, _ := Config{Format: FormatDiscord}.Payload(ev)
	var discordObj map[string]any
	json.Unmarshal(discord, &discordObj)
	if _, ok := discordObj["content"]; !ok {
		t.Errorf("payload discord tanpa field content: %s", discord)
	}

	generic, _ := Config{Format: FormatGeneric}.Payload(ev)
	var g map[string]any
	json.Unmarshal(generic, &g)
	for _, k := range []string{"severity", "message", "cluster", "node"} {
		if _, ok := g[k]; !ok {
			t.Errorf("payload generic tanpa field %s", k)
		}
	}
}

func TestSendDeliversEvent(t *testing.T) {
	var got map[string]any
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method != http.MethodPost {
			t.Errorf("metode %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content-type %q", ct)
		}
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &got)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	cl := NewClient()
	cfg := Config{URL: srv.URL + "/hook", Enabled: true, Format: FormatSlack}
	if err := cl.Send(cfg, Event{Severity: "error", Message: "boom", Cluster: "prod"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotPath != "/hook" {
		t.Errorf("path %q", gotPath)
	}
	text, _ := got["text"].(string)
	if text == "" || !contains(text, "boom") {
		t.Errorf("payload tidak memuat pesan: %v", got)
	}
}

func TestSendSkipsWhenDisabled(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()

	cl := NewClient()
	if err := cl.Send(Config{URL: srv.URL, Enabled: false}, Event{Severity: "error", Message: "x"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if called {
		t.Error("webhook dipanggil padahal nonaktif")
	}
}

func TestSendErrorOnNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		io.WriteString(w, "err")
	}))
	defer srv.Close()

	cl := NewClient()
	err := cl.Send(Config{URL: srv.URL, Enabled: true}, Event{Severity: "error", Message: "x"})
	if err == nil {
		t.Fatal("status 500 seharusnya menghasilkan error")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (sub == "" || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
