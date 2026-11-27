package extractor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/januarsyah901/pocong-patrol/internal/domain"
)

func TestKeywordFallback(t *testing.T) {
	for _, tt := range []struct {
		text     string
		category domain.Category
		severity domain.Severity
	}{
		{"LAMPU jalan mati", domain.CategoryLampuJalan, domain.SeveritySedang},
		{"aspal retak", domain.CategoryJalanRusak, domain.SeveritySedang},
		{"selokan mampet", domain.CategoryDrainase, domain.SeveritySedang},
		{"trotoar rusak", domain.CategoryInfrastrukturLain, domain.SeveritySedang},
		{"lampu jalan, gelap total!", domain.CategoryLampuJalan, domain.SeverityTinggi},
		{"lubang gede", domain.CategoryJalanRusak, domain.SeverityTinggi},
		{"tutup got hilang", domain.CategoryDrainase, domain.SeverityTinggi},
		{"rambu jatuh", domain.CategoryInfrastrukturLain, domain.SeverityTinggi},
		{"bahaya kecelakaan", domain.CategoryInfrastrukturLain, domain.SeverityTinggi},
		{"halo lagi ngapain", domain.CategoryBukanLaporan, domain.SeveritySedang},
		{"selamat pagi", domain.CategoryBukanLaporan, domain.SeveritySedang},
		{"", domain.CategoryBukanLaporan, domain.SeveritySedang},
	} {
		t.Run(tt.text, func(t *testing.T) {
			got := (KeywordFallbackExtractor{}).Extract(tt.text)
			isReport := tt.category != domain.CategoryBukanLaporan
			if got.Category != tt.category || got.Severity != tt.severity || got.Confidence != 0 ||
				!got.NeedsReview || got.IsReport != isReport || (got.Summary != "") != isReport {
				t.Fatalf("Extract(%q) = %+v", tt.text, got)
			}
		})
	}
	got := (KeywordFallbackExtractor{}).Extract("lampu " + strings.Repeat("é", 130))
	if utf8.RuneCountInString(got.Summary) != 120 {
		t.Fatalf("expected a 120-character summary, got %q", got.Summary)
	}
}
