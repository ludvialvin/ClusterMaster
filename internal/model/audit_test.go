package model

import (
	"testing"
	"time"
)

func TestAuditLogAddAndOrder(t *testing.T) {
	a := NewAuditLog()
	a.Add(AuditEntry{Action: "query", Summary: "first", Time: time.Now()})
	a.Add(AuditEntry{Action: "query", Summary: "second", Time: time.Now()})

	list := a.List(10)
	if len(list) != 2 {
		t.Fatalf("dapat %d entri", len(list))
	}
	if list[0].Summary != "second" {
		t.Errorf("entri terbaru seharusnya di indeks 0, dapat %q", list[0].Summary)
	}
}

func TestAuditLogMaxEntries(t *testing.T) {
	a := NewAuditLog()
	for i := 0; i < MaxAuditEntries+50; i++ {
		a.Add(AuditEntry{Action: "query"})
	}
	if a.Len() != MaxAuditEntries {
		t.Fatalf("panjang %d, ingin %d", a.Len(), MaxAuditEntries)
	}
}

func TestAuditLogFilter(t *testing.T) {
	a := NewAuditLog()
	a.Add(AuditEntry{Action: "query", ClusterID: "cl-1", Success: true})
	a.Add(AuditEntry{Action: "deploy", ClusterID: "cl-1", Success: true})
	a.Add(AuditEntry{Action: "query", ClusterID: "cl-2", Success: false})

	if got := a.Filter("query", "", false, 10); len(got) != 2 {
		t.Errorf("filter action: %d", len(got))
	}
	if got := a.Filter("", "cl-1", false, 10); len(got) != 2 {
		t.Errorf("filter cluster: %d", len(got))
	}
	if got := a.Filter("", "", true, 10); len(got) != 1 {
		t.Errorf("filter failed: %d", len(got))
	}
	if got := a.Filter("query", "cl-1", false, 10); len(got) != 1 {
		t.Errorf("filter gabungan: %d", len(got))
	}
}

func TestAuditLogClear(t *testing.T) {
	a := NewAuditLog()
	a.Add(AuditEntry{Action: "query"})
	a.Clear()
	if a.Len() != 0 {
		t.Errorf("setelah Clear masih %d", a.Len())
	}
}
