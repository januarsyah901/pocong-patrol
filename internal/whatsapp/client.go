package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const graphURL = "https://graph.facebook.com/v21.0/"
const maxMediaBytes = 5 * 1024 * 1024

var ErrMediaTooLarge = errors.New("WhatsApp media exceeds 5 MB")
var fixtureID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

type WhatsAppClient interface {
	SendText(ctx context.Context, to, text string) error
	DownloadMedia(ctx context.Context, mediaID string) ([]byte, error)
}

type GraphClient struct {
	phoneNumberID string
	token         string
	http          *http.Client
}

func NewGraphClient(phoneNumberID, token string) *GraphClient {
	return &GraphClient{phoneNumberID, token, &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (c *GraphClient) SendText(ctx context.Context, to, text string) error {
	body, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp", "to": to, "type": "text",
		"text": map[string]string{"body": text},
	})
	if err != nil {
		return errors.New("encode WhatsApp reply")
	}
	endpoint := graphURL + url.PathEscape(c.phoneNumberID) + "/messages"
	for attempt := 0; ; attempt++ {
		response, err := c.request(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return err
		}
		response.Body.Close()
		status := response.StatusCode
		if status >= 200 && status < 300 {
			return nil
		}
		if status < 500 || status >= 600 || attempt == 1 {
			return fmt.Errorf("WhatsApp send returned HTTP %d", status)
		}
	}
}

func (c *GraphClient) DownloadMedia(ctx context.Context, mediaID string) ([]byte, error) {
	response, err := c.request(ctx, http.MethodGet, graphURL+url.PathEscape(mediaID), nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("WhatsApp media lookup returned HTTP %d", response.StatusCode)
	}
	var metadata struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&metadata); err != nil {
		return nil, errors.New("invalid WhatsApp media metadata")
	}
	mediaURL, err := url.Parse(metadata.URL)
	if err != nil || mediaURL.Scheme != "https" || mediaURL.User != nil ||
		(!strings.EqualFold(mediaURL.Hostname(), "lookaside.fbsbx.com") && !strings.EqualFold(mediaURL.Hostname(), "graph.facebook.com")) {
		return nil, errors.New("invalid WhatsApp media URL")
	}
	download, err := c.request(ctx, http.MethodGet, mediaURL.String(), nil)
	if err != nil {
		return nil, err
	}
	defer download.Body.Close()
	if download.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("WhatsApp media download returned HTTP %d", download.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(download.Body, maxMediaBytes+1))
	if err != nil {
		return nil, errors.New("read WhatsApp media")
	}
	if len(data) > maxMediaBytes {
		return nil, ErrMediaTooLarge
	}
	return data, nil
}

func (c *GraphClient) request(ctx context.Context, method, endpoint string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, errors.New("build WhatsApp API request")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("WhatsApp API request failed")
	}
	return response, nil
}

type DryRunClient struct {
	Logger           *slog.Logger
	FixtureDirectory string
}

func (c DryRunClient) SendText(ctx context.Context, _ string, text string) error {
	c.Logger.InfoContext(ctx, "WhatsApp dry-run reply", "text", text)
	return nil
}

// DownloadMedia reads operator-supplied local fixtures by media ID in dry-run mode.
func (c DryRunClient) DownloadMedia(_ context.Context, id string) ([]byte, error) {
	if c.FixtureDirectory == "" || !fixtureID.MatchString(id) {
		return nil, errors.New("invalid WhatsApp dry-run media ID")
	}
	file, err := os.Open(filepath.Join(c.FixtureDirectory, id))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxMediaBytes+1))
	if len(data) > maxMediaBytes {
		return nil, ErrMediaTooLarge
	}
	return data, err
}
