package service

import (
	"testing"
	"time"

	"go-webbackup/internal/model"
)

func TestRetentionPlan(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 3, 5, 0, 0, time.UTC) }
	bs := []model.Backup{
		{ID: 1, CreatedAt: day(2025, 1, 1)},   // first of 2025
		{ID: 2, CreatedAt: day(2025, 1, 2)},   // old daily
		{ID: 3, CreatedAt: day(2026, 1, 1)},   // first of 2026
		{ID: 4, CreatedAt: day(2026, 10, 1)},  // first of October
		{ID: 5, CreatedAt: day(2026, 10, 2)},  // old daily
		{ID: 6, CreatedAt: day(2026, 11, 20)}, // first of November that is stored
		{ID: 7, CreatedAt: day(2026, 11, 25)}, // 8 days old
		{ID: 8, CreatedAt: day(2026, 12, 1)},  // first of December, within the daily period too
		{ID: 9, CreatedAt: day(2026, 12, 3)},  // today
	}
	check := func(name string, days, months, years int, wantDel []uint, wantClass map[uint]string) {
		t.Helper()
		del, class := retentionPlan(append([]model.Backup(nil), bs...), now, time.UTC, days, months, years)
		got := map[uint]bool{}
		for _, id := range del {
			got[id] = true
		}
		if len(got) != len(wantDel) {
			t.Errorf("%s: deleted %v, want %v", name, del, wantDel)
		}
		for _, id := range wantDel {
			if !got[id] {
				t.Errorf("%s: backup %d should be deleted (got %v)", name, id, del)
			}
		}
		for id, c := range wantClass {
			if class[id] != c {
				t.Errorf("%s: backup %d is %q, want %q", name, id, class[id], c)
			}
		}
	}
	check("keep everything", 0, 0, 0, nil, map[uint]string{1: "daily", 9: "daily"})
	check("daily only", 7, 0, 0, []uint{1, 2, 3, 4, 5, 6, 7}, nil)
	check("daily and monthly", 7, 3, 0, []uint{1, 2, 3, 5, 7}, map[uint]string{4: "monthly", 6: "monthly", 8: "monthly", 9: "daily"})
	check("all three", 7, 3, 2, []uint{2, 5, 7}, map[uint]string{1: "yearly", 3: "yearly", 4: "monthly", 6: "monthly"})
	check("yearly expired", 7, 0, 1, []uint{1, 2, 4, 5, 6, 7}, map[uint]string{3: "yearly"})
}

func TestSafeAndMask(t *testing.T) {
	for in, want := range map[string]string{"shop": "shop", "../etc": ".._etc", "..": "_", ".": "_", "a/b": "a_b", "": "_", "-x y": "-x_y", "ação": "a__o"} {
		if got := safe(in); got != want {
			t.Errorf("safe(%q) = %q, want %q", in, got, want)
		}
	}
	if got := mask("Access denied (using password: hunter22)", "hunter22", ""); got != "Access denied (using password: ***)" {
		t.Fatal(got)
	}
}
