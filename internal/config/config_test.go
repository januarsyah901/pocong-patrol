package config

import "testing"

func TestParseBBox(t *testing.T) {
	want := BBox{110.35, -7.79, 110.45, -7.66}
	if got, err := ParseBBox("110.35, -7.79, 110.45, -7.66"); err != nil || got != want {
		t.Fatalf("ParseBBox returned %+v, %v", got, err)
	}
	for _, input := range []string{"0,0,1", "NaN,0,1,1", "0,-91,1,1", "-181,0,1,1", "0,0,181,1", "0,0,1,91", "1,0,1,1", "0,2,1,1"} {
		if _, err := ParseBBox(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestLoadRejectsMissingSecrets(t *testing.T) {
	values := map[string]string{
		"WHATSAPP_APP_SECRET":   "test-app-secret",
		"WHATSAPP_VERIFY_TOKEN": "test-verify-token",
		"DATABASE_URL":          "postgres://localhost/test",
		"PHONE_PEPPER":          "test-pepper",
		"ADMIN_JWT_SECRET":      "test-secret",
		"REPLY_ENC_KEY":         "0000000000000000000000000000000000000000000000000000000000000001",
	}
	for key, value := range values {
		t.Setenv(key, value)
	}
	for _, key := range []string{"PORT", "WHATSAPP_DRY_RUN", "LLM_DISABLED", "PILOT_BBOX"} {
		t.Setenv(key, map[string]string{
			"PORT": "8080", "WHATSAPP_DRY_RUN": "true", "LLM_DISABLED": "true",
			"PILOT_BBOX": "110.3500,-7.7900,110.4500,-7.6600",
		}[key])
	}
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	for key := range values {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "")
			if _, err := Load(); err == nil {
				t.Errorf("Load accepted missing %s", key)
			}
		})
	}
}
