package domain

import (
	"cmp"
	"crypto/rand"
	"math/big"
)

type Category string

const (
	CategoryLampuJalan        Category = "lampu_jalan"
	CategoryJalanRusak        Category = "jalan_rusak"
	CategoryDrainase          Category = "drainase"
	CategoryInfrastrukturLain Category = "infrastruktur_lain"
	CategoryBukanLaporan      Category = "bukan_laporan"
)

type Severity string

const (
	SeverityRendah Severity = "rendah"
	SeveritySedang Severity = "sedang"
	SeverityTinggi Severity = "tinggi"
)

func (s Severity) Rank() int {
	switch s {
	case SeverityRendah:
		return 1
	case SeveritySedang:
		return 2
	case SeverityTinggi:
		return 3
	default:
		return 0
	}
}

func CompareSeverity(a, b Severity) int {
	return cmp.Compare(a.Rank(), b.Rank())
}

type IssueStatus string

const (
	StatusBaru          IssueStatus = "baru"
	StatusTerverifikasi IssueStatus = "terverifikasi"
	StatusDiproses      IssueStatus = "diproses"
	StatusSelesai       IssueStatus = "selesai"
	StatusDitolak       IssueStatus = "ditolak"
	StatusDibukaKembali IssueStatus = "dibuka_kembali"
)

// CanTransition follows the lifecycle states in spec.md FR-015, the automatic
// transitions in FR-016, and the US5 acceptance scenario for terverifikasi to diproses.
func CanTransition(from, to IssueStatus) bool {
	switch from {
	case StatusBaru:
		return to == StatusTerverifikasi || to == StatusDitolak
	case StatusTerverifikasi:
		return to == StatusDiproses || to == StatusDitolak
	case StatusDiproses:
		return to == StatusSelesai || to == StatusDitolak
	case StatusSelesai:
		return to == StatusDibukaKembali
	case StatusDibukaKembali:
		return to == StatusDiproses || to == StatusTerverifikasi
	default:
		return false
	}
}

type GeoSource string

const (
	GeoPin      GeoSource = "pin"
	GeoGeocoded GeoSource = "geocoded"
	GeoUnknown  GeoSource = "unknown"
)

type ConversationState string

const (
	StateIdle             ConversationState = "IDLE"
	StateExtracting       ConversationState = "EXTRACTING"
	StateAwaitingLocation ConversationState = "AWAITING_LOCATION"
	StateConfirmed        ConversationState = "CONFIRMED"
)

const ticketAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

func GenerateTicketCode() (string, error) {
	code := []byte("PP-XXXX")
	limit := big.NewInt(int64(len(ticketAlphabet)))
	for i := 3; i < len(code); i++ {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		code[i] = ticketAlphabet[index.Int64()]
	}
	return string(code), nil
}
