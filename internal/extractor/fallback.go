package extractor

import (
	"strings"
	"unicode"

	"github.com/januarsyah901/pocong-patrol/internal/domain"
)

type KeywordFallbackExtractor struct{}

func (KeywordFallbackExtractor) Extract(text string) Extraction {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	normalized := " " + strings.Join(words, " ") + " "
	has := func(keywords ...string) bool {
		for _, keyword := range keywords {
			if strings.Contains(normalized, " "+keyword+" ") {
				return true
			}
		}
		return false
	}

	result := Extraction{
		Category: domain.CategoryBukanLaporan, Severity: domain.SeveritySedang,
		Confidence: 0, NeedsReview: true,
	}
	hazard := has("bahaya", "jatuh", "kecelakaan", "gelap total", "lubang gede", "tutup got hilang")
	switch {
	case has("lampu", "pju", "gelap", "tiang", "listrik", "mati"):
		result.Category = domain.CategoryLampuJalan
	case has("got", "selokan", "drainase", "saluran", "mampet", "tersumbat"):
		result.Category = domain.CategoryDrainase
	case has("trotoar", "rambu", "jembatan", "infrastruktur", "fasilitas umum"):
		result.Category = domain.CategoryInfrastrukturLain
	case has("lubang", "bolong", "aspal", "jalan", "rusak", "retak", "amblas"):
		result.Category = domain.CategoryJalanRusak
	case hazard:
		result.Category = domain.CategoryInfrastrukturLain
	}
	if hazard {
		result.Severity = domain.SeverityTinggi
	} else if result.Category != domain.CategoryBukanLaporan && has("rusak ringan", "retak kecil", "lubang kecil") {
		result.Severity = domain.SeverityRendah
	}
	result.IsReport = result.Category != domain.CategoryBukanLaporan
	if result.IsReport {
		result.LocationText = streetLocation(text)
		result.HasEnoughLocation = result.LocationText != ""
		runes := []rune(strings.TrimSpace(text))
		result.Summary = string(runes[:min(len(runes), 120)])
	}
	return result
}
