package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestVerifySignature(t *testing.T) {
	body := []byte("{\n \"entry\": []\n}")
	mac := hmac.New(sha256.New, []byte("test-key"))
	mac.Write(body)
	signature := fmt.Sprintf("sha256=%x", mac.Sum(nil))
	for _, tt := range []struct {
		name, signature, secret string
		body                    []byte
		want                    bool
	}{
		{"valid", signature, "test-key", body, true},
		{"missing", "", "test-key", body, false},
		{"tampered", signature, "test-key", []byte(`{"entry":[]}`), false},
		{"malformed", "sha256=none", "test-key", body, false},
		{"wrong key", signature, "wrong-key", body, false},
		{"missing key", signature, "", body, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := VerifySignature(tt.body, tt.signature, tt.secret); got != tt.want {
				t.Fatalf("VerifySignature = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseWebhook(t *testing.T) {
	body := []byte(`{"entry":[{"changes":[
		{"value":{"statuses":[{"id":"delivered","status":"delivered"}]}},
		{"value":{"messages":[
			{"id":"t","from":"621","type":"text","text":{"body":"lampu mati"}},
			{"id":"i","from":"622","type":"image","image":{"id":"media","caption":"got rusak"}},
			{"id":"l","from":"623","type":"location","location":{"latitude":-7.7,"longitude":110.4}}
		]}}
	]}]}`)
	messages, err := ParseWebhook(body)
	if err != nil || len(messages) != 3 {
		t.Fatalf("ParseWebhook = %+v, %v", messages, err)
	}
	if m := messages[0]; m.WAMID != "t" || m.From != "621" || m.Type != "text" || m.Text != "lampu mati" {
		t.Fatalf("text message = %+v", m)
	}
	if m := messages[1]; m.Type != "image" || m.MediaID != "media" || m.Caption != "got rusak" {
		t.Fatalf("image message = %+v", m)
	}
	if m := messages[2]; m.Type != "location" || m.Location == nil || *m.Location != (Location{-7.7, 110.4}) {
		t.Fatalf("location message = %+v", m)
	}
	messages, err = ParseWebhook([]byte(`{"entry":[{"changes":[{"value":{"statuses":[{"id":"t"}]}}]}]}`))
	if err != nil || len(messages) != 0 {
		t.Fatalf("status-only callback = %+v, %v", messages, err)
	}
}
