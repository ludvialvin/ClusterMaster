package model

import (
	"testing"
	"time"
)

func TestQueryHistoryAddAndLimit(t *testing.T) {
	h := NewQueryHistory()
	for i := 0; i < MaxQueryHistory+10; i++ {
		h.Add(QueryHistoryItem{Statement: "SELECT 1", At: time.Now()})
	}
	if h.Len() != MaxQueryHistory {
		t.Fatalf("panjang riwayat %d, ingin %d", h.Len(), MaxQueryHistory)
	}
}

func TestQueryHistoryNewestFirst(t *testing.T) {
	h := NewQueryHistory()
	h.Add(QueryHistoryItem{Statement: "first"})
	h.Add(QueryHistoryItem{Statement: "second"})
	list := h.List(10)
	if len(list) != 2 {
		t.Fatalf("dapat %d entri", len(list))
	}
	if list[0].Statement != "second" {
		t.Errorf("entri terbaru seharusnya di indeks 0, dapat %q", list[0].Statement)
	}
}

func TestQueryHistoryListLimit(t *testing.T) {
	h := NewQueryHistory()
	for i := 0; i < 5; i++ {
		h.Add(QueryHistoryItem{Statement: "q"})
	}
	if got := len(h.List(2)); got != 2 {
		t.Errorf("List(2) mengembalikan %d", got)
	}
	if got := len(h.List(0)); got != 5 {
		t.Errorf("List(0) seharusnya semua, dapat %d", got)
	}
	if got := len(h.List(100)); got != 5 {
		t.Errorf("List(100) seharusnya semua, dapat %d", got)
	}
}

func TestQueryHistoryClear(t *testing.T) {
	h := NewQueryHistory()
	h.Add(QueryHistoryItem{Statement: "x"})
	h.Clear()
	if h.Len() != 0 {
		t.Errorf("setelah Clear masih %d", h.Len())
	}
	if got := h.List(5); len(got) != 0 {
		t.Errorf("List setelah Clear: %d", len(got))
	}
}
