// Command sim exercises a local Pocong Patrol stack with synthetic WhatsApp events.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"
)

type object = map[string]any

type simulator struct {
	base, secret, prefix string
	client               *http.Client
	sequence             int
}

type issue struct {
	ID          string
	Ticket      string `json:"ticket_code"`
	Status      string
	Count       int  `json:"report_count"`
	NeedsReview bool `json:"needs_review"`
}

func main() {
	base := flag.String("url", "http://localhost:18088", "local server base URL")
	mode := flag.String("mode", "demo", "demo, text, image, pin, dedup, or challenge")
	from := flag.String("from", "", "synthetic sender to reuse across turns")
	text := flag.String("text", "lampu jalan depan gang 3 mati, gelap banget", "message text or image caption")
	media := flag.String("media", "demo-photo", "local dry-run fixture ID")
	lat := flag.Float64("lat", -7.745, "pin latitude")
	lng := flag.Float64("lng", 110.407, "pin longitude")
	paced := flag.Bool("paced", false, "pace the demo to three minutes")
	flag.Parse()

	jar, _ := cookiejar.New(nil)
	s := &simulator{strings.TrimRight(*base, "/"), os.Getenv("WHATSAPP_APP_SECRET"),
		fmt.Sprintf("sim-%x", randomID()), &http.Client{Timeout: 8 * time.Second, Jar: jar,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, 0}
	sender := *from
	if sender == "" {
		sender = s.prefix + "-a"
	}
	var err error
	switch *mode {
	case "challenge":
		err = s.challenge()
	case "text", "image", "pin":
		err = s.send(sender, *mode, *text, *media, *lat, *lng)
		if err == nil {
			fmt.Printf("Accepted %s from %s\n", *mode, sender)
		}
	case "dedup", "demo":
		err = s.play(*mode == "demo", *paced)
	default:
		err = errors.New("invalid mode")
	}
	if err != nil {
		log.Fatal(err)
	}
}

func (s *simulator) challenge() error {
	token := os.Getenv("WHATSAPP_VERIFY_TOKEN")
	if token == "" {
		return errors.New("WHATSAPP_VERIFY_TOKEN is required")
	}
	params := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {token}, "hub.challenge": {"pocong-sim"}}
	response, err := s.client.Get(s.base + "/webhook/whatsapp?" + params.Encode())
	if err != nil {
		return errors.New("challenge request could not reach server")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 256))
	if err != nil || response.StatusCode != http.StatusOK || string(body) != "pocong-sim" {
		return fmt.Errorf("challenge verification failed (HTTP %d)", response.StatusCode)
	}
	fmt.Println("Challenge verified")
	return nil
}

func (s *simulator) send(from, kind, text, media string, lat, lng float64) error {
	if s.secret == "" {
		return errors.New("WHATSAPP_APP_SECRET is required")
	}
	s.sequence++
	message := object{"from": from, "id": fmt.Sprintf("%s-%d", s.prefix, s.sequence)}
	switch kind {
	case "text":
		message["type"] = "text"
		message["text"] = object{"body": text}
	case "image":
		message["type"] = "image"
		message["image"] = object{"id": media, "caption": text}
	case "pin":
		message["type"] = "location"
		message["location"] = object{"latitude": lat, "longitude": lng}
	}
	payload := object{"object": "whatsapp_business_account", "entry": []object{
		{"changes": []object{{"field": "messages", "value": object{"messages": []object{message}}}}},
	}}
	return s.request(http.MethodPost, "/webhook/whatsapp", payload, true, nil)
}

func (s *simulator) request(method, path string, payload object, signed bool, result any) error {
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	request, err := http.NewRequest(method, s.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if signed {
		mac := hmac.New(sha256.New, []byte(s.secret))
		mac.Write(body)
		request.Header.Set("X-Hub-Signature-256", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	}
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: HTTP %d", method, path, response.StatusCode)
	}
	if result != nil {
		return json.NewDecoder(response.Body).Decode(result)
	}
	return nil
}

func randomID() [12]byte {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		log.Fatal(err)
	}
	return id
}
