package persona

import (
	"fmt"
	"strings"

	"github.com/januarsyah901/pocong-patrol/internal/domain"
)

type PersonaFormatter struct{}

const (
	PinPrompt         = "Tolong kirim pin lokasi WhatsApp di area layanan untuk melengkapi laporanmu."
	DescriptionPrompt = "Tolong kirim deskripsi singkat masalahnya beserta pin lokasi."
	Timeout           = "Waktu untuk melengkapi lokasi sudah habis. Silakan kirim laporan baru beserta pin lokasi."
	UnsupportedMedia  = "Maaf, kami hanya menerima teks, foto, dan pin lokasi."
	NotAReport        = "Hai! Kamu bisa melaporkan kerusakan lampu jalan, jalan, saluran air, atau fasilitas umum."
	Help              = "Ceritakan kerusakannya dan kirim pin lokasi. Foto boleh ditambahkan.\nKetik status PP-XXXX untuk cek tiket atau batal untuk membatalkan draf."
	Cancelled         = "Draf laporanmu sudah dibatalkan."
	NoDraft           = "Saat ini belum ada draf laporan yang bisa dibatalkan."
	StatusUsage       = "Ketik status diikuti kode tiketmu, misalnya status PP-XXXX."
	TicketNotFound    = "Maaf, tiket itu tidak ditemukan. Coba cek lagi kodenya, ya."
)

func (PersonaFormatter) WithPrivacy(reply string, first bool) string {
	if first {
		return reply + "\nLaporan tampil di peta tanpa nomor HP kamu."
	}
	return reply
}

func (PersonaFormatter) Confirmation(ticket string, category domain.Category, location string,
	severity domain.Severity, merged bool, count int32) string {
	reply := fmt.Sprintf("Laporan %s diterima.", ticket)
	if severity == domain.SeverityTinggi {
		reply = fmt.Sprintf("Laporan %s diterima dengan prioritas tinggi.", ticket)
	} else {
		reply += " Pocong ronda udah catat!"
	}
	if merged {
		return reply + fmt.Sprintf("\n%d warga sudah melaporkan lokasi ini.", count)
	}
	name := strings.ReplaceAll(string(category), "_", " ")
	if category == domain.CategoryDrainase {
		name = "saluran air"
	}
	if category == domain.CategoryInfrastrukturLain {
		name = "fasilitas umum"
	}
	return reply + fmt.Sprintf("\n%s di %s (tingkat %s).", name, strings.Join(strings.Fields(location), " "), severity)
}

func (PersonaFormatter) StatusUpdate(ticket, status string) string {
	return fmt.Sprintf("Tiket %s sekarang %s.", ticket, strings.ReplaceAll(status, "_", " "))
}

func (p PersonaFormatter) Status(ticket, status string, count int32) string {
	return p.StatusUpdate(ticket, status) + fmt.Sprintf("\n%d warga sudah melaporkan lokasi ini.", count)
}
