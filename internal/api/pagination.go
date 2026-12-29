// Pagination & pencarian untuk daftar job dan backup.
package api

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/clustermaster/clustermaster/internal/model"
)

// PerPageJobs dan PerPageBackups adalah jumlah baris per halaman.
const (
	PerPageJobs    = 15
	PerPageBackups = 15
)

// pageInfo adalah hasil pemotongan daftar untuk satu halaman.
type pageInfo struct {
	Page     int
	Pages    int
	PerPage  int
	Total    int
	Query    string
	HasPrev  bool
	HasNext  bool
	PrevPage int
	NextPage int
	From     int
	To       int
}

// paginate memotong items sesuai halaman yang diminta (1-based).
// Mengembalikan potongan dan info halaman.
func paginate[T any](items []T, page, per int) ([]T, pageInfo) {
	if per <= 0 {
		per = 15
	}
	total := len(items)
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	from := (page - 1) * per
	to := from + per
	if from > total {
		from = total
	}
	if to > total {
		to = total
	}
	info := pageInfo{
		Page: page, Pages: pages, PerPage: per, Total: total,
		HasPrev: page > 1, HasNext: page < pages,
		PrevPage: page - 1, NextPage: page + 1,
		From: from + 1, To: to,
	}
	if total == 0 {
		info.From = 0
		info.To = 0
	}
	return items[from:to], info
}

// pageParam membaca parameter ?page= dengan aman.
func pageParam(q url.Values) int {
	n, err := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// filterJobs menyaring job berdasarkan kata kunci pada status, aksi, cluster,
// atau ID. Pencarian tidak peka huruf besar/kecil.
func filterJobs(jobs []*model.Job, q string) []*model.Job {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return jobs
	}
	out := make([]*model.Job, 0, len(jobs))
	for _, j := range jobs {
		if j == nil {
			continue
		}
		hay := strings.ToLower(strings.Join([]string{
			j.ID, j.ClusterID, j.ClusterName, j.Action, j.Status, j.Title, j.Target, j.Error,
		}, " "))
		if strings.Contains(hay, q) {
			out = append(out, j)
		}
	}
	return out
}

// filterBackups menyaring backup berdasarkan kata kunci pada cluster, target,
// status, file, atau database.
func filterBackups(items []*model.Backup, q string) []*model.Backup {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return items
	}
	out := make([]*model.Backup, 0, len(items))
	for _, b := range items {
		if b == nil {
			continue
		}
		hay := strings.ToLower(strings.Join([]string{
			b.ID, b.ClusterID, b.ClusterName, b.TargetID, b.TargetName, b.TargetType,
			b.Status, b.FileName, b.Location, b.Trigger, b.NodeName, b.Error,
			strings.Join(b.Databases, " "),
		}, " "))
		if strings.Contains(hay, q) {
			out = append(out, b)
		}
	}
	return out
}
