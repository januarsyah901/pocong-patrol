package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

func VerifySignature(body []byte, signature, secret string) bool {
	value, ok := strings.CutPrefix(signature, "sha256=")
	if !ok || len(value) != sha256.Size*2 || secret == "" {
		return false
	}
	provided, err := hex.DecodeString(value)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(provided, mac.Sum(nil))
}

type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type Payload struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	Caption  string    `json:"caption,omitempty"`
	MediaID  string    `json:"media_id,omitempty"`
	Location *Location `json:"location,omitempty"`
}

type Message struct {
	WAMID string
	From  string
	Payload
}

type media struct {
	ID      string `json:"id"`
	Caption string `json:"caption"`
}

type graphMessage struct {
	ID   string `json:"id"`
	From string `json:"from"`
	Type string `json:"type"`
	Text struct {
		Body string `json:"body"`
	} `json:"text"`
	Image    media     `json:"image"`
	Audio    media     `json:"audio"`
	Voice    media     `json:"voice"`
	Video    media     `json:"video"`
	Document media     `json:"document"`
	Sticker  media     `json:"sticker"`
	Location *Location `json:"location"`
}

func ParseWebhook(body []byte) ([]Message, error) {
	var event struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Messages []graphMessage `json:"messages"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, err
	}
	var messages []Message
	for _, entry := range event.Entry {
		for _, change := range entry.Changes {
			for _, incoming := range change.Value.Messages {
				if incoming.ID == "" || incoming.From == "" || incoming.Type == "" {
					return nil, errors.New("message requires id, from and type")
				}
				var attachment media
				switch incoming.Type {
				case "image":
					attachment = incoming.Image
				case "audio":
					attachment = incoming.Audio
				case "voice":
					attachment = incoming.Voice
				case "video":
					attachment = incoming.Video
				case "document":
					attachment = incoming.Document
				case "sticker":
					attachment = incoming.Sticker
				}
				messages = append(messages, Message{WAMID: incoming.ID, From: incoming.From, Payload: Payload{
					Type: incoming.Type, Text: incoming.Text.Body, Caption: attachment.Caption,
					MediaID: attachment.ID, Location: incoming.Location,
				}})
			}
		}
	}
	return messages, nil
}
