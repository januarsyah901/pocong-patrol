package config

import (
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

type BBox struct{ MinLng, MinLat, MaxLng, MaxLat float64 }

type Config struct {
	DatabaseURL           string
	PhonePepper           string
	ReplyEncKey           [32]byte
	AdminJWTSecret        string
	Port                  int
	WhatsAppAppSecret     string
	WhatsAppVerifyToken   string
	WhatsAppAccessToken   string
	WhatsAppPhoneNumberID string
	WhatsAppDryRun        bool
	LLMDisabled           bool
	PilotBBox             BBox
}

func Load() (Config, error) {
	var cfg Config
	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	cfg.PhonePepper = os.Getenv("PHONE_PEPPER")
	cfg.AdminJWTSecret = os.Getenv("ADMIN_JWT_SECRET")
	cfg.WhatsAppAppSecret = os.Getenv("WHATSAPP_APP_SECRET")
	cfg.WhatsAppVerifyToken = os.Getenv("WHATSAPP_VERIFY_TOKEN")
	cfg.WhatsAppAccessToken = os.Getenv("WHATSAPP_ACCESS_TOKEN")
	cfg.WhatsAppPhoneNumberID = os.Getenv("WHATSAPP_PHONE_NUMBER_ID")
	for _, secret := range []struct{ name, value string }{
		{"DATABASE_URL", cfg.DatabaseURL},
		{"PHONE_PEPPER", cfg.PhonePepper},
		{"ADMIN_JWT_SECRET", cfg.AdminJWTSecret},
		{"WHATSAPP_APP_SECRET", cfg.WhatsAppAppSecret},
		{"WHATSAPP_VERIFY_TOKEN", cfg.WhatsAppVerifyToken},
	} {
		if strings.TrimSpace(secret.value) == "" {
			return Config{}, fmt.Errorf("%s is required", secret.name)
		}
	}
	key, err := hex.DecodeString(os.Getenv("REPLY_ENC_KEY"))
	if err != nil || len(key) != len(cfg.ReplyEncKey) {
		return Config{}, fmt.Errorf("REPLY_ENC_KEY must contain 64 hexadecimal characters")
	}
	copy(cfg.ReplyEncKey[:], key)
	cfg.Port, err = strconv.Atoi(envOr("PORT", "8080"))
	if err != nil || cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("PORT must be an integer between 1 and 65535")
	}
	cfg.WhatsAppDryRun, err = strconv.ParseBool(envOr("WHATSAPP_DRY_RUN", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("WHATSAPP_DRY_RUN must be a boolean")
	}
	if !cfg.WhatsAppDryRun && (strings.TrimSpace(cfg.WhatsAppAccessToken) == "" || strings.TrimSpace(cfg.WhatsAppPhoneNumberID) == "") {
		return Config{}, fmt.Errorf("WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID are required outside dry-run mode")
	}
	cfg.LLMDisabled, err = strconv.ParseBool(envOr("LLM_DISABLED", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("LLM_DISABLED must be a boolean")
	}
	cfg.PilotBBox, err = ParseBBox(envOr("PILOT_BBOX", "110.3500,-7.7900,110.4500,-7.6600"))
	if err != nil {
		return Config{}, fmt.Errorf("PILOT_BBOX: %w", err)
	}
	return cfg, nil
}

func envOr(name, fallback string) string {
	if value, exists := os.LookupEnv(name); exists {
		return value
	}
	return fallback
}

func ParseBBox(value string) (BBox, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 4 {
		return BBox{}, fmt.Errorf("expected minLng,minLat,maxLng,maxLat")
	}
	var coords [4]float64
	for i, part := range parts {
		coordinate, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(coordinate) {
			return BBox{}, fmt.Errorf("coordinate %d must be a number", i+1)
		}
		coords[i] = coordinate
	}
	minLng, minLat, maxLng, maxLat := coords[0], coords[1], coords[2], coords[3]
	if minLng < -180 || maxLng > 180 || minLat < -90 || maxLat > 90 ||
		minLng >= maxLng || minLat >= maxLat {
		return BBox{}, fmt.Errorf("bounds must be within WGS84 and strictly increasing")
	}
	return BBox{minLng, minLat, maxLng, maxLat}, nil
}
