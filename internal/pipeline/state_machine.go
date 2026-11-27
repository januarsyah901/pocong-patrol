package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/domain"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/media"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

const descriptionReply = "Tolong kirim deskripsi singkat masalahnya beserta pin lokasi."
const scopeReply = "Kamu bisa melaporkan kerusakan lampu jalan, jalan, saluran air, atau fasilitas umum."

// ChatStateMachine runs each conversation transition in the worker's job transaction.
type ChatStateMachine struct {
	processor *Processor
}

func (m ChatStateMachine) handle(ctx context.Context, q *sqlc.Queries, job sqlc.Job,
	payload whatsapp.Payload, text string, reply func(string) error) error {
	p := m.processor
	if err := q.EnsureConversation(ctx, job.ReporterID); err != nil {
		return errors.New("initialize conversation")
	}
	draft, err := q.LockConversation(ctx, job.ReporterID)
	if err != nil {
		return errors.New("lock conversation")
	}
	reset := func(state domain.ConversationState) error {
		return resetConversation(ctx, q, job.ReporterID, state)
	}
	if draft.State == string(domain.StateAwaitingLocation) && draft.ExpiresAt.Valid &&
		!draft.ExpiresAt.Time.After(time.Now()) {
		if err := p.expireDraft(ctx, q, draft); err != nil {
			return err
		}
		draft = sqlc.Conversation{}
	}

	pending := draft.State == string(domain.StateAwaitingLocation)
	var result extractor.Extraction
	var location extractor.Extraction
	var photo string
	if draft.DraftMedia.Valid {
		photo = "/uploads/" + draft.DraftMedia.String
	}
	switch {
	case pending && draft.DraftText.Valid:
		if err := json.Unmarshal(draft.DraftExtraction, &result); err != nil {
			return errors.New("decode conversation extraction")
		}
		result.NeedsReview = draft.DraftNeedsReview
		if payload.Type == "text" {
			location.LocationText = strings.TrimSpace(text)
			location.HasEnoughLocation = location.LocationText != ""
		}
		text = draft.DraftText.String
	default:
		if strings.TrimSpace(text) == "" {
			if photo == "" && payload.Type != "image" {
				return reply(descriptionReply)
			}
			text = ""
		} else {
			if !pending {
				if err := reset(domain.StateExtracting); err != nil {
					return err
				}
			}
			result, err = p.extractor.Extract(ctx, extractor.CitizenMessage{Text: text})
			if err != nil {
				return errors.New("extract WhatsApp report")
			}
			if result.NeedsReview {
				p.logger.InfoContext(ctx, "WhatsApp keyword fallback", "job_id", job.ID,
					"category", result.Category, "severity", result.Severity,
					"confidence", result.Confidence, "needs_review", result.NeedsReview)
			}
			if !result.IsReport {
				if pending {
					return reply(descriptionReply)
				}
				if err := reset(domain.StateIdle); err != nil {
					return err
				}
				return reply(scopeReply)
			}
			location = result
		}
	}

	keepPhoto := false
	if payload.Type == "image" && photo == "" && !draft.DraftText.Valid {
		photo, err = p.storePhoto(ctx, payload.MediaID)
		if errors.Is(err, whatsapp.ErrMediaTooLarge) || errors.Is(err, media.ErrInvalidImage) {
			if !pending {
				if err := reset(domain.StateIdle); err != nil {
					return err
				}
			}
			return reply(invalidPhotoReply)
		}
		if err != nil {
			return err
		}
		defer func() {
			if !keepPhoto {
				if err := p.media.Remove(photo); err != nil {
					p.logger.WarnContext(ctx, "could not remove uncommitted photo", "job_id", job.ID)
				}
			}
		}()
	}

	point, source, resolved := p.resolveLocation(ctx, location, payload.Location)
	if text == "" || !resolved {
		var extraction []byte
		if text != "" {
			extraction, err = json.Marshal(result)
			if err != nil {
				return errors.New("encode conversation extraction")
			}
		}
		var filename string
		if photo != "" {
			filename = path.Base(photo)
		}
		if err := q.SaveConversationDraft(ctx, sqlc.SaveConversationDraftParams{
			ReporterID: job.ReporterID, DraftText: optionalText(text), DraftMedia: optionalText(filename),
			DraftExtraction: extraction, DraftNeedsReview: result.NeedsReview, ReplyToEnc: job.ReplyToEnc,
		}); err != nil {
			return errors.New("save conversation draft")
		}
		prompt := pinReply
		if text == "" {
			prompt = descriptionReply
		}
		if err := reply(prompt); err != nil {
			return err
		}
		keepPhoto = true
		return nil
	}

	code, err := persistReport(ctx, q, job, result, text, point, source, photo)
	if err != nil {
		return err
	}
	if err := reset(domain.StateConfirmed); err != nil {
		return err
	}
	category := strings.ReplaceAll(string(result.Category), "_", " ")
	label := strings.Join(strings.Fields(point.Label), " ")
	if err := reply(fmt.Sprintf("Laporan %s diterima.\n%s di %s (tingkat %s).", code, category, label, result.Severity)); err != nil {
		return err
	}
	keepPhoto = true
	return nil
}

func (p *Processor) storePhoto(ctx context.Context, mediaID string) (string, error) {
	data, err := p.client.DownloadMedia(ctx, mediaID)
	if errors.Is(err, whatsapp.ErrMediaTooLarge) {
		return "", err
	}
	if err != nil {
		return "", errors.New("download WhatsApp photo")
	}
	photo, err := p.media.Store(bytes.NewReader(data))
	if errors.Is(err, media.ErrInvalidImage) {
		return "", err
	}
	if err != nil {
		return "", errors.New("store WhatsApp photo")
	}
	return photo, nil
}

func optionalText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func resetConversation(ctx context.Context, q *sqlc.Queries, reporterID pgtype.UUID, state domain.ConversationState) error {
	if err := q.ResetConversation(ctx, sqlc.ResetConversationParams{ReporterID: reporterID, State: string(state)}); err != nil {
		return errors.New("reset conversation")
	}
	return nil
}
