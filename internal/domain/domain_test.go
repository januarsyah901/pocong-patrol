package domain

import (
	"regexp"
	"testing"
)

func TestGenerateTicketCode(t *testing.T) {
	pattern := regexp.MustCompile(`^PP-[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{4}$`)
	for range 100 {
		code, err := GenerateTicketCode()
		if err != nil || !pattern.MatchString(code) {
			t.Fatalf("GenerateTicketCode returned %q, %v", code, err)
		}
	}
}

func TestCompareSeverity(t *testing.T) {
	if CompareSeverity(SeverityRendah, SeveritySedang) != -1 ||
		CompareSeverity(SeverityTinggi, SeveritySedang) != 1 ||
		CompareSeverity(SeveritySedang, SeveritySedang) != 0 {
		t.Fatal("severity comparison did not follow rendah < sedang < tinggi")
	}
}

func TestCanTransition(t *testing.T) {
	for _, tc := range []struct {
		from, to IssueStatus
		allowed  bool
	}{
		{StatusBaru, StatusTerverifikasi, true},
		{StatusBaru, StatusDitolak, true},
		{StatusTerverifikasi, StatusDiproses, true},
		{StatusTerverifikasi, StatusDitolak, true},
		{StatusDiproses, StatusSelesai, true},
		{StatusDiproses, StatusDitolak, true},
		{StatusSelesai, StatusDibukaKembali, true},
		{StatusDibukaKembali, StatusDiproses, true},
		{StatusDibukaKembali, StatusTerverifikasi, true},
		{StatusBaru, StatusDiproses, false},
		{StatusBaru, StatusSelesai, false},
		{StatusSelesai, StatusDiproses, false},
		{StatusDitolak, StatusBaru, false},
		{StatusSelesai, StatusBaru, false},
		{StatusBaru, StatusBaru, false},
		{"invalid", StatusTerverifikasi, false},
	} {
		if got := CanTransition(tc.from, tc.to); got != tc.allowed {
			t.Errorf("CanTransition(%q, %q) = %t, want %t", tc.from, tc.to, got, tc.allowed)
		}
	}
}
