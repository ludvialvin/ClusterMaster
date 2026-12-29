package engine

import (
	"testing"
	"time"

	"github.com/clustermaster/clustermaster/internal/model"
)

// TestNextCronTimeInTimezone memastikan ekspresi cron dievaluasi pada zona
// waktu jadwal, bukan zona server.
func TestNextCronTimeInTimezone(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Skipf("tzone tidak tersedia: %v", err)
	}
	// 02:00 di Jakarta = 19:00 UTC hari sebelumnya.
	base := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	got, err := nextCronTimeIn("0 2 * * *", base, jakarta)
	if err != nil {
		t.Fatalf("nextCronTimeIn: %v", err)
	}
	local := got.In(jakarta)
	if local.Hour() != 2 || local.Minute() != 0 {
		t.Fatalf("jam lokal %02d:%02d, ingin 02:00", local.Hour(), local.Minute())
	}
	if got.UTC().Hour() != 19 {
		t.Errorf("UTC %02d:00, ingin 19:00 (02:00 Jakarta)", got.UTC().Hour())
	}
}

// TestNextCronTimeSameInstantAcrossZones memastikan zona berbeda memberi
// waktu absolut yang berbeda untuk jam lokal yang sama.
func TestNextCronTimeSameInstantAcrossZones(t *testing.T) {
	jakarta, err1 := time.LoadLocation("Asia/Jakarta")
	tokyo, err2 := time.LoadLocation("Asia/Tokyo")
	if err1 != nil || err2 != nil {
		t.Skip("tzone tidak tersedia")
	}
	base := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	a, err := nextCronTimeIn("0 2 * * *", base, jakarta)
	if err != nil {
		t.Fatal(err)
	}
	b, err := nextCronTimeIn("0 2 * * *", base, tokyo)
	if err != nil {
		t.Fatal(err)
	}
	if a.Equal(b) {
		t.Fatal("zona berbeda seharusnya menghasilkan instan yang berbeda")
	}
	// Jakarta (UTC+7) dan Tokyo (UTC+9) sama-sama menjalankan 02:00 lokal,
	// sehingga 02:00 Tokyo terjadi 2 jam lebih awal dalam waktu absolut.
	if diff := a.Sub(b); diff != 2*time.Hour {
		t.Errorf("selisih %v, ingin 2h", diff)
	}
}

// TestScheduleLocation memastikan zona kosong/tidak valid jatuh ke zona lokal
// dan zona valid dipakai apa adanya.
func TestScheduleLocation(t *testing.T) {
	if got := scheduleLocation(nil); got != time.Local {
		t.Error("jadwal nil seharusnya memakai zona lokal")
	}
	if got := scheduleLocation(&model.BackupSchedule{}); got != time.Local {
		t.Error("timezone kosong seharusnya memakai zona lokal")
	}
	if got := scheduleLocation(&model.BackupSchedule{Timezone: "Ngawur/Zona"}); got != time.Local {
		t.Error("zona tidak valid seharusnya jatuh ke zona lokal")
	}
	got := scheduleLocation(&model.BackupSchedule{Timezone: "Asia/Jakarta"})
	if got.String() != "Asia/Jakarta" {
		t.Errorf("zona valid tidak dipakai: %v", got)
	}
}

// TestValidTimezone memeriksa validasi nama zona.
func TestValidTimezone(t *testing.T) {
	if !validTimezone("") {
		t.Error("string kosong seharusnya valid")
	}
	if !validTimezone("Asia/Jakarta") {
		t.Error("Asia/Jakarta seharusnya valid")
	}
	if validTimezone("Ngawur/Zona") {
		t.Error("zona tak dikenal seharusnya tidak valid")
	}
}

// TestCreateScheduleTimezone memastikan jadwal menyimpan timezone dan
// next-run dihitung pada zona tersebut; zona invalid ditolak.
func TestCreateScheduleTimezone(t *testing.T) {
	e := newTestEngine(t)
	c := deployFor(t, e, "tz-demo", model.TypeReplication, model.TopologyAsync, "db-1", "db-2")

	target, err := e.CreateTarget(BackupTargetInput{
		Name: "tz-target", Type: model.BackupTargetLocal, Path: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("target: %v", err)
	}

	sc, err := e.CreateSchedule(c.ID, ScheduleInput{
		Name: "tz-sched", TargetID: target.ID, Cron: "0 2 * * *",
		Enabled: true, Timezone: "Asia/Jakarta",
	})
	if err != nil {
		t.Fatalf("CreateSchedule: %v", err)
	}
	if sc.Timezone != "Asia/Jakarta" {
		t.Errorf("timezone tersimpan %q", sc.Timezone)
	}
	if sc.NextRunAt == nil {
		t.Fatal("NextRunAt kosong")
	}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	next := sc.NextRunAt.In(loc)
	if next.Hour() != 2 || next.Minute() != 0 {
		t.Errorf("next run lokal %02d:%02d, ingin 02:00", next.Hour(), next.Minute())
	}

	// Zona tidak dikenal harus ditolak.
	if _, err := e.CreateSchedule(c.ID, ScheduleInput{
		TargetID: target.ID, Cron: "0 2 * * *", Timezone: "Ngawur/Zona",
	}); err == nil {
		t.Error("zona tidak valid seharusnya ditolak")
	}
}
