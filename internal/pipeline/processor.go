package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
	"github.com/januarsyah901/pocong-patrol/internal/media"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/ratelimit"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

const throttleReply = "Maaf, batas pesan atau laporan sudah tercapai. Silakan coba lagi nanti."
const unsupportedReply = "Maaf, kami hanya menerima teks, foto, dan pin lokasi."
const longMessageReply = "Maaf, pesannya terlalu panjang. Tolong kirim ulang dengan maksimal 1.000 karakter."

const pinReply = "Tolong kirim ulang laporan dengan pin lokasi di area layanan."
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
	if strings.TrimSpace(text) == "" {
		return reply("Tolong kirim deskripsi singkat masalahnya beserta pin lokasi.")
	}

	result, err := p.extractor.Extract(ctx, extractor.CitizenMessage{Text: text})
	if err != nil {
		return errors.New("extract WhatsApp report")
	}
	if result.NeedsReview {
		p.logger.InfoContext(ctx, "WhatsApp keyword fallback", "job_id", job.ID,
			"category", result.Category, "severity", result.Severity,
			"confidence", result.Confidence, "needs_review", result.NeedsReview)
	}
	if !result.IsReport {
		return reply("Kamu bisa melaporkan kerusakan lampu jalan, jalan, saluran air, atau fasilitas umum.")
	}

	point, source, ok := p.resolveLocation(ctx, result, payload.Location)
	if !ok {
		return reply(pinReply)
	}
	var photo string
	saved := false
	if payload.Type == "image" {
		data, err := p.client.DownloadMedia(ctx, payload.MediaID)
		if errors.Is(err, whatsapp.ErrMediaTooLarge) {
			return reply(invalidPhotoReply)
		}
		if err != nil {
			return errors.New("download WhatsApp photo")
		}
		photo, err = p.media.Store(bytes.NewReader(data))
		if errors.Is(err, media.ErrInvalidImage) {
			return reply(invalidPhotoReply)
		}
		if err != nil {
			return errors.New("store WhatsApp photo")
		}
		defer func() {
			if !saved {
				if err := p.media.Remove(photo); err != nil {
					p.logger.WarnContext(ctx, "could not remove uncommitted photo", "job_id", job.ID)
				}
			}
		}()
	}
	code, err := persistReport(ctx, queries, job, result, text, point, source, photo)
	if err != nil {
		return err
	}
	category := strings.ReplaceAll(string(result.Category), "_", " ")
	label := strings.Join(strings.Fields(point.Label), " ")
	if err := reply(fmt.Sprintf("Laporan %s diterima.\n%s di %s (tingkat %s).", code, category, label, result.Severity)); err != nil {
		return err
	}
	saved = true
	return nil
}

func (p *Processor) resolveLocation(ctx context.Context, result extractor.Extraction, pin *whatsapp.Location) (geocoder.Point, domain.GeoSource, bool) {
	if pin != nil {
		point := geocoder.Point{Lat: pin.Latitude, Lng: pin.Longitude, Label: "pin WhatsApp"}
		return point, domain.GeoPin, point.Within(p.bbox)
	}
	if !result.HasEnoughLocation {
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

// The worker wraps these writes in a savepoint within the job transaction.
func persistReport(ctx context.Context, queries *sqlc.Queries, job sqlc.Job, result extractor.Extraction,
	text string, point geocoder.Point, source domain.GeoSource, photo string) (string, error) {
	for range 10 {
		code, err := domain.GenerateTicketCode()
		if err != nil {
			return "", errors.New("generate intake ticket")
		}
		id, err := queries.CreateIntakeIssue(ctx, sqlc.CreateIntakeIssueParams{
			TicketCode: code, Category: string(result.Category), Severity: string(result.Severity),
			Lng: point.Lng, Lat: point.Lat, CentroidSource: string(source), Summary: result.Summary,
			LocationLabel: point.Label, NeedsReview: result.NeedsReview,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", errors.New("create intake issue")
		}
		if err := queries.InsertIntakeReport(ctx, sqlc.InsertIntakeReportParams{
			IssueID: id, ReporterID: job.ReporterID, Wamid: job.Wamid,
			RawText: pgtype.Text{String: text, Valid: true}, Lat: point.Lat, Lng: point.Lng,
			GeoSource: string(source), PhotoUrl: pgtype.Text{String: photo, Valid: photo != ""},
			Confidence: result.Confidence, NeedsReview: result.NeedsReview,
		}); err != nil {
			return "", errors.New("insert intake report")
		}
		if err := queries.InsertIntakeStatusEvent(ctx, id); err != nil {
			return "", errors.New("insert intake status event")
		}
		return code, nil
	}
	return "", errors.New("could not allocate unique intake ticket")
}
