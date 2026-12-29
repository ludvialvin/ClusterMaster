package api

import (
	"net/url"
	"testing"

	"github.com/clustermaster/clustermaster/internal/model"
)

func TestPaginate(t *testing.T) {
	items := make([]int, 40)
	for i := range items {
		items[i] = i
	}

	got, info := paginate(items, 1, 15)
	if len(got) != 15 || info.Total != 40 || info.Pages != 3 || !info.HasNext || info.HasPrev {
		t.Fatalf("halaman 1: %+v (%d item)", info, len(got))
	}
	if got[0] != 0 {
		t.Errorf("item pertama=%d", got[0])
	}

	got, info = paginate(items, 3, 15)
	if len(got) != 10 {
		t.Fatalf("halaman terakhir seharusnya 10 item, dapat %d", len(got))
	}
	if info.HasNext {
		t.Error("halaman terakhir tidak boleh HasNext")
	}
	if got[0] != 30 {
		t.Errorf("item pertama halaman 3=%d", got[0])
	}
}

func TestPaginateOutOfRange(t *testing.T) {
	items := []int{1, 2, 3}
	_, info := paginate(items, 99, 15)
	if info.Page != 1 {
		t.Errorf("halaman di luar jangkauan seharusnya dijepit ke 1, dapat %d", info.Page)
	}
	if info.Pages != 1 {
		t.Errorf("pages=%d", info.Pages)
	}
}

func TestPaginateEmpty(t *testing.T) {
	got, info := paginate([]int{}, 1, 15)
	if len(got) != 0 || info.Total != 0 || info.From != 0 || info.To != 0 {
		t.Fatalf("daftar kosong: %+v", info)
	}
	if info.Pages != 1 {
		t.Errorf("pages=%d", info.Pages)
	}
}

func TestFilterJobs(t *testing.T) {
	jobs := []*model.Job{
		{ID: "jb-1", Action: "deploy", Status: "success", ClusterName: "prod-orders", Title: "Deploy cluster prod-orders"},
		{ID: "jb-2", Action: "backup", Status: "failed", ClusterName: "staging", Title: "Back up staging", Error: "timeout"},
		{ID: "jb-3", Action: "rescan", Status: "running", ClusterName: "prod-orders", Title: "Health check"},
	}

	if got := filterJobs(jobs, ""); len(got) != 3 {
		t.Errorf("tanpa kata kunci: %d", len(got))
	}
	if got := filterJobs(jobs, "PROD"); len(got) != 2 {
		t.Errorf("filter 'PROD' (case-insensitive): %d", len(got))
	}
	if got := filterJobs(jobs, "timeout"); len(got) != 1 || got[0].ID != "jb-2" {
		t.Errorf("filter error: %+v", got)
	}
	if got := filterJobs(jobs, "ngawur"); len(got) != 0 {
		t.Errorf("kata kunci tak cocok: %d", len(got))
	}
}

func TestFilterBackups(t *testing.T) {
	items := []*model.Backup{
		{ID: "bk-1", ClusterName: "prod-orders", TargetName: "s3-prod", Status: "success", FileName: "orders.sql.gz", Databases: []string{"app", "orders"}},
		{ID: "bk-2", ClusterName: "staging", TargetName: "local", Status: "failed", Error: "disk full"},
	}
	if got := filterBackups(items, ""); len(got) != 2 {
		t.Errorf("tanpa kata kunci: %d", len(got))
	}
	if got := filterBackups(items, "s3-prod"); len(got) != 1 || got[0].ID != "bk-1" {
		t.Errorf("filter target: %+v", got)
	}
	if got := filterBackups(items, "orders"); len(got) != 1 {
		t.Errorf("filter nama database/file: %d", len(got))
	}
	if got := filterBackups(items, "disk"); len(got) != 1 || got[0].ID != "bk-2" {
		t.Errorf("filter error: %+v", got)
	}
}

func TestPageParam(t *testing.T) {
	cases := map[string]int{"": 1, "1": 1, "3": 3, "0": 1, "-5": 1, "abc": 1, " 4 ": 4}
	for in, want := range cases {
		q := url.Values{"page": {in}}
		if got := pageParam(q); got != want {
			t.Errorf("pageParam(%q)=%d, ingin %d", in, got, want)
		}
	}
}
