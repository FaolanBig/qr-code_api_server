package qrcode

import (
	"math"
	"strings"
	"testing"
)

func TestURLPayload(t *testing.T) {
	payload, err := URLPayload("https://example.com/path?q=hello")
	if err != nil || payload != "https://example.com/path?q=hello" {
		t.Fatalf("URLPayload() = %q, %v", payload, err)
	}
	if _, err := URLPayload("ftp://example.com"); err == nil {
		t.Fatal("expected unsupported URL scheme to fail")
	}
	if _, err := URLPayload("https://user:password@example.com"); err == nil {
		t.Fatal("expected URL credentials to fail")
	}
}

func TestVCardPayload(t *testing.T) {
	payload, err := VCardPayload("Ada", "Lovelace", "Analytical Engines", "Mathematician", "+44 123", "ada@example.com", "https://example.com", "London")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"BEGIN:VCARD", "N:Lovelace;Ada;;;", "EMAIL;TYPE=INTERNET:ada@example.com", "END:VCARD"} {
		if !strings.Contains(payload, expected) {
			t.Errorf("vCard payload missing %q", expected)
		}
	}
}

func TestWiFiPayload(t *testing.T) {
	payload, err := WiFiPayload("Guest;Network", "password:123", "WPA", true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, "S:Guest\\;Network") || !strings.Contains(payload, "H:true") {
		t.Fatalf("unexpected Wi-Fi payload: %q", payload)
	}
}

func TestCalendarPayload(t *testing.T) {
	payload, err := CalendarPayload("Review", "Quarterly review", "Office", "2026-12-01T09:30:00Z", "2026-12-01T10:30:00Z", "UTC", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"BEGIN:VEVENT", "DTSTART:20261201T093000Z", "DTEND:20261201T103000Z", "END:VCALENDAR"} {
		if !strings.Contains(payload, expected) {
			t.Errorf("calendar payload missing %q", expected)
		}
	}
}

func TestCalendarPayloadRejectsEndBeforeOrAtStart(t *testing.T) {
	tests := []struct {
		name    string
		start   string
		end     string
		allDay  bool
		wantErr string
	}{
		{"timed before", "2026-12-01T10:30:00Z", "2026-12-01T09:30:00Z", false, "end must be after start"},
		{"timed equal", "2026-12-01T10:30:00Z", "2026-12-01T10:30:00Z", false, "end must be after start"},
		{"all-day before", "2026-12-02", "2026-12-01", true, "end must be after start"},
		{"all-day equal", "2026-12-02", "2026-12-02", true, "end must be after start"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := CalendarPayload("Review", "", "", test.start, test.end, "", test.allDay)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("CalendarPayload() error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

func TestFileAndNumberPayload(t *testing.T) {
	payload, err := FilePayload("hello.txt", "text/plain", "aGVsbG8=")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, "data:text/plain;name=hello.txt;base64,aGVsbG8=") {
		t.Fatalf("unexpected file payload: %q", payload)
	}
	if _, err := NumberPayload("+1 (555) 123-4567"); err != nil {
		t.Fatal(err)
	}
	if _, err := NumberPayload("hello"); err == nil {
		t.Fatal("expected invalid number to fail")
	}
}

func TestSuggestedTypePayloads(t *testing.T) {
	tests := []struct {
		name   string
		fn     func() (string, error)
		prefix string
	}{
		{"email", func() (string, error) { return EmailPayload("user@example.com", "Hello", "World") }, "mailto:"},
		{"sms", func() (string, error) { return SMSPayload("+15551234567", "Hi") }, "smsto:"},
		{"geolocation", func() (string, error) { return GeolocationPayload(51.5074, -0.1278, "London") }, "geo:"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload, err := test.fn()
			if err != nil || !strings.HasPrefix(payload, test.prefix) {
				t.Fatalf("payload = %q, %v", payload, err)
			}
		})
	}
}

func TestFiniteGeolocationCoordinates(t *testing.T) {
	for _, coordinates := range [][2]float64{
		{math.NaN(), 0},
		{0, math.Inf(1)},
	} {
		if _, err := GeolocationPayload(coordinates[0], coordinates[1], ""); err == nil {
			t.Fatalf("expected non-finite coordinates to fail: %+v", coordinates)
		}
	}
}
