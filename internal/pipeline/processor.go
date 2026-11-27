package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/ratelimit"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

const throttleReply = "Maaf, batas pesan atau laporan sudah tercapai. Silakan coba lagi nanti."
const unsupportedReply = "Maaf, kami hanya menerima teks, foto, dan pin lokasi."
const longMessageReply = "Maaf, pesannya terlalu panjang. Tolong kirim ulang dengan maksimal 1.000 karakter."

type Processor struct {
	client      whatsapp.WhatsAppClient
	limiter     ratelimit.ReporterLimiter
	replyKey    [32]byte
	llmDisabled bool
	logger      *slog.Logger
}

func NewProcessor(client whatsapp.WhatsAppClient, replyKey [32]byte, llmDisabled bool, logger *slog.Logger) *Processor {
	return &Processor{client: client, replyKey: replyKey, llmDisabled: llmDisabled, logger: logger}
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
	var text string
	switch payload.Type {
	case "text":
		text = payload.Text
	case "image":
		text = payload.Caption
	case "location":
		return p.client.SendText(ctx, to, "Pin lokasi diterima. Tolong kirim deskripsi singkat masalahnya.")
	default:
		return p.client.SendText(ctx, to, unsupportedReply)
	}
	if ratelimit.MessageTooLong(text) {
		return p.client.SendText(ctx, to, longMessageReply)
	}
	if payload.Type == "image" && text == "" {
		return p.client.SendText(ctx, to, "Foto diterima. Tolong kirim deskripsi singkat masalahnya.")
	}

	reply := "Pesan sudah diterima. Terima kasih!"
	if p.llmDisabled {
		result := (extractor.KeywordFallbackExtractor{}).Extract(text)
		p.logger.InfoContext(ctx, "WhatsApp keyword fallback", "job_id", job.ID,
			"category", result.Category, "severity", result.Severity,
			"confidence", result.Confidence, "needs_review", result.NeedsReview)
		if !result.IsReport {
			reply = "Kamu bisa melaporkan kerusakan lampu jalan, jalan, saluran air, atau fasilitas umum."
		}
	}
	return p.client.SendText(ctx, to, reply)
}
