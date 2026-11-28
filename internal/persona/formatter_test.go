package persona

import (
	"strings"
	"testing"

	"github.com/januarsyah901/pocong-patrol/internal/domain"
)

func TestConfirmationTone(t *testing.T) {
	f := PersonaFormatter{}
	for _, severity := range []domain.Severity{domain.SeverityRendah, domain.SeveritySedang, domain.SeverityTinggi} {
		for _, merged := range []bool{false, true} {
			message := f.Confirmation("PP-7K3Q", domain.CategoryJalanRusak, "Jalan\nMelati", severity, merged, 2)
			if strings.Contains(message, "Pocong ronda") != (severity != domain.SeverityTinggi) ||
				strings.Contains(message, "prioritas tinggi") != (severity == domain.SeverityTinggi) {
				t.Fatalf("wrong tone for %s: %q", severity, message)
			}
			if !strings.Contains(message, "PP-7K3Q") || strings.Contains(message, "2 warga") != merged {
				t.Fatalf("wrong confirmation for merged=%v: %q", merged, message)
			}
			if strings.Contains(message, "nomor HP") || f.WithPrivacy(message, false) != message {
				t.Fatalf("unexpected privacy notice: %q", message)
			}
			checkFirstReply(t, f.WithPrivacy(message, true))
		}
	}
}

func TestShortReplies(t *testing.T) {
	f := PersonaFormatter{}
	for _, message := range []string{PinPrompt, DescriptionPrompt, Timeout, UnsupportedMedia, NotAReport,
		Help, Cancelled, NoDraft, StatusUsage, TicketNotFound, f.Status("PP-7K3Q", "dibuka_kembali", 2)} {
		checkFirstReply(t, f.WithPrivacy(message, true))
	}
}

func checkFirstReply(t *testing.T, message string) {
	t.Helper()
	if strings.Count(message, "\n") >= 4 || !strings.HasSuffix(message, "\nLaporan tampil di peta tanpa nomor HP kamu.") {
		t.Fatalf("expected at most four lines with privacy notice: %q", message)
	}
}
