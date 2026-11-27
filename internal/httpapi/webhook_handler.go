package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/crypto"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

type webhookDB interface {
	Begin(context.Context) (pgx.Tx, error)
}

type webhookHandler struct {
	db     webhookDB
	cfg    config.Config
	logger *slog.Logger
}

func (h webhookHandler) verify(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	token := sha256.Sum256([]byte(query.Get("hub.verify_token")))
	expected := sha256.Sum256([]byte(h.cfg.WhatsAppVerifyToken))
	if query.Get("hub.mode") != "subscribe" || h.cfg.WhatsAppVerifyToken == "" ||
		subtle.ConstantTimeCompare(token[:], expected[:]) != 1 {
		WriteError(w, http.StatusForbidden, "FORBIDDEN", "Webhook verification failed")
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = io.WriteString(w, query.Get("hub.challenge"))
}

func (h webhookHandler) receive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024*1024))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			WriteError(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Webhook body exceeds 1 MB")
		} else {
			WriteError(w, http.StatusBadRequest, "INVALID_BODY", "Could not read webhook body")
		}
		return
	}
	if !whatsapp.VerifySignature(body, r.Header.Get("X-Hub-Signature-256"), h.cfg.WhatsAppAppSecret) {
		WriteError(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "Webhook signature verification failed")
		return
	}
	messages, err := whatsapp.ParseWebhook(body)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Invalid webhook payload")
		return
	}
	for _, message := range messages {
		if err := h.enqueue(r.Context(), message); err != nil {
			h.logger.ErrorContext(r.Context(), "webhook enqueue failed", "request_id", RequestID(r.Context()))
			WriteError(w, http.StatusServiceUnavailable, "QUEUE_UNAVAILABLE", "Could not enqueue webhook")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "accepted"})
}

func (h webhookHandler) enqueue(ctx context.Context, message whatsapp.Message) error {
	payload, err := json.Marshal(message.Payload)
	if err != nil {
		return err
	}
	reply, err := crypto.EncryptReply(h.cfg.ReplyEncKey, message.From)
	if err != nil {
		return err
	}
	phoneHash := crypto.HashPhone(message.From, h.cfg.PhonePepper)
	err = pgx.BeginFunc(ctx, h.db, func(tx pgx.Tx) error {
		queries := sqlc.New(tx)
		reporter, err := queries.UpsertReporter(ctx, phoneHash)
		if err != nil {
			return err
		}
		_, err = queries.EnqueueJob(ctx, sqlc.EnqueueJobParams{
			Wamid: message.WAMID, ReporterID: reporter.ID, Payload: payload, ReplyToEnc: reply,
		})
		// A duplicate rolls back the reporter upsert as well.
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
