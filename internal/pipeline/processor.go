package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
	"github.com/januarsyah901/pocong-patrol/internal/media"
	"github.com/januarsyah901/pocong-patrol/internal/ratelimit"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

const throttleReply = "Maaf, batas pesan atau laporan sudah tercapai. Silakan coba lagi nanti."
const unsupportedReply = "Maaf, kami hanya menerima teks, foto, dan pin lokasi."
const longMessageReply = "Maaf, pesannya terlalu panjang. Tolong kirim ulang dengan maksimal 1.000 karakter."

const pinReply = "Tolong kirim pin lokasi WhatsApp di area layanan untuk melengkapi laporanmu."
const privacyNotice = "Privasi aman: laporan tampil di peta tanpa nomor HP kamu."
const invalidPhotoReply = "Tolong kirim foto JPEG, PNG, atau WebP dengan ukuran maksimal 5 MB."

type Processor struct {
	client    whatsapp.WhatsAppClient
	limiter   ratelimit.ReporterLimiter
	replyKey  [32]byte
	extractor extractor.Extractor
	geocoder  geocoder.Geocoder
	media     media.MediaStore
	bbox      config.BBox
	logger    *slog.Logger
}

func NewProcessor(client whatsapp.WhatsAppClient, replyKey [32]byte, extraction extractor.Extractor,
	geo geocoder.Geocoder, store media.MediaStore, bbox config.BBox, logger *slog.Logger) *Processor {
	return &Processor{client: client, replyKey: replyKey, extractor: extraction,
		geocoder: geo, media: store, bbox: bbox, logger: logger}
}
func (p *Processor) HandleJob(ctx context.Context, queries *sqlc.Queries, job sqlc.Job) error {
	to, err := crypto.DecryptReply(p.replyKey, job.ReplyToEnc)
	if err != nil {
		return errors.New("decrypt WhatsApp reply address")
	}
	allowed, err := p.limiter.Allow(ctx, queries, job.ReporterID)
	if err != nil {
		return errors.New("check reporter rate limit")
	}
	if !allowed {
		p.logger.InfoContext(ctx, "WhatsApp job throttled", "job_id", job.ID)
		return p.client.SendText(ctx, to, throttleReply)
	}

	var payload whatsapp.Payload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return errors.New("decode WhatsApp job payload")
	}
	first, err := queries.IsFirstReporterJob(ctx, sqlc.IsFirstReporterJobParams{ReporterID: job.ReporterID, JobID: job.ID})
	if err != nil {
		return errors.New("check first WhatsApp interaction")
	}
	reply := func(text string) error {
		if first.Bool {
			text += "\n" + privacyNotice
		}
		return p.client.SendText(ctx, to, text)
	}

	var text string
	switch payload.Type {
	case "text", "location":
		text = payload.Text
	case "image":
		text = payload.Caption
	default:
		return reply(unsupportedReply)
	}
	if ratelimit.MessageTooLong(text) {
		return reply(longMessageReply)
	}
	return (ChatStateMachine{processor: p}).handle(ctx, queries, job, payload, text, reply)
}

func (p *Processor) resolveLocation(ctx context.Context, result extractor.Extraction, pin *whatsapp.Location) (geocoder.Point, domain.GeoSource, bool) {
	if pin != nil {
		point := geocoder.Point{Lat: pin.Latitude, Lng: pin.Longitude, Label: "pin WhatsApp"}
		return point, domain.GeoPin, point.Within(p.bbox)
	}
	if !result.HasEnoughLocation || result.LocationText == "" {
		return geocoder.Point{}, domain.GeoUnknown, false
	}
	point, found, err := p.geocoder.Geocode(ctx, result.LocationText)
	if err != nil {
		p.logger.WarnContext(ctx, "report geocoding failed", "error", err)
		return geocoder.Point{}, domain.GeoUnknown, false
	}
	if point.Label == "" {
		point.Label = result.LocationText
	}
	return point, domain.GeoGeocoded, found && point.Within(p.bbox)
}

// The worker wraps report persistence and conversation changes in the same savepoint.
func persistReport(ctx context.Context, queries *sqlc.Queries, job sqlc.Job, result extractor.Extraction,
	text string, point geocoder.Point, source domain.GeoSource, photo string) (string, error) {
	receipt, err := (DedupEngine{}).Record(ctx, queries, job, result, text, point, source, photo)
	if err != nil {
		return "", err
	}
	if receipt.Merged {
		return fmt.Sprintf("Laporan %s diterima.\n%d warga sudah melaporkan lokasi ini.", receipt.TicketCode, receipt.ReportCount), nil
	}
	category := strings.ReplaceAll(string(result.Category), "_", " ")
	label := strings.Join(strings.Fields(point.Label), " ")
	return fmt.Sprintf("Laporan %s diterima.\n%s di %s (tingkat %s).", receipt.TicketCode, category, label, result.Severity), nil
}
