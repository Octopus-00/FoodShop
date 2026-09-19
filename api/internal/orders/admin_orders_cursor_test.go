package orders

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAdminOrderCursorValidationAndFilterIdentity(t *testing.T) {
	status := OrderStatusPending
	position := AdminOrderCursorPosition{CreatedAt: time.Date(2026, 9, 19, 12, 34, 56, 123456000, time.UTC), ID: 42}
	encoded, err := encodeAdminOrderCursor(position, AdminOrderCursorNext, AdminOrderCursorFilter{Status: &status, Query: "Client"})
	if err != nil {
		t.Fatal(err)
	}
	got, direction, err := decodeAdminOrderCursor(encoded, AdminOrderCursorFilter{Status: &status, Query: "Client"})
	if err != nil || got != position || direction != AdminOrderCursorNext {
		t.Fatalf("cursor=%+v direction=%s err=%v", got, direction, err)
	}
	other := OrderStatusDelivered
	for _, test := range []struct {
		name, cursor string
		status       *OrderStatus
		query        string
	}{
		{"base64", "%%%", &status, "Client"},
		{"json", base64.RawURLEncoding.EncodeToString([]byte("{")), &status, "Client"},
		{"size", strings.Repeat("a", adminOrderCursorMaxLength+1), &status, "Client"},
		{"status mismatch", encoded, &other, "Client"},
		{"query mismatch", encoded, &status, "Other"},
		{"version", changedAdminOrderCursor(t, encoded, "v", 2), &status, "Client"},
		{"timestamp", changedAdminOrderCursor(t, encoded, "created_at", "2026-02-30T12:00:00Z"), &status, "Client"},
		{"timestamp offset", changedAdminOrderCursor(t, encoded, "created_at", "2026-09-19T14:34:56.123456+02:00"), &status, "Client"},
		{"id zero", changedAdminOrderCursor(t, encoded, "id", "0"), &status, "Client"},
		{"id negative", changedAdminOrderCursor(t, encoded, "id", "-1"), &status, "Client"},
		{"id leading zero", changedAdminOrderCursor(t, encoded, "id", "042"), &status, "Client"},
		{"id overflow", changedAdminOrderCursor(t, encoded, "id", "9223372036854775808"), &status, "Client"},
		{"direction", changedAdminOrderCursor(t, encoded, "direction", "sideways"), &status, "Client"},
		{"unknown field", base64.RawURLEncoding.EncodeToString(append(decodedAdminOrderCursor(t, encoded)[:len(decodedAdminOrderCursor(t, encoded))-1], []byte(`,"extra":true}`)...)), &status, "Client"},
		{"duplicate field", base64.RawURLEncoding.EncodeToString(append(decodedAdminOrderCursor(t, encoded)[:len(decodedAdminOrderCursor(t, encoded))-1], []byte(`,"id":"42"}`)...)), &status, "Client"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := decodeAdminOrderCursor(test.cursor, AdminOrderCursorFilter{Status: test.status, Query: test.query}); !errors.Is(err, ErrInvalidAdminOrderFilter) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestAdminOrderB1CursorFingerprintIsRejectedAfterFilterExpansion(t *testing.T) {
	position := AdminOrderCursorPosition{CreatedAt: time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC), ID: 42}
	filter := AdminOrderCursorFilter{Query: "Client"}
	encoded, err := encodeAdminOrderCursor(position, AdminOrderCursorNext, filter)
	if err != nil {
		t.Fatal(err)
	}
	var payload adminOrderCursorPayload
	if err := json.Unmarshal(decodedAdminOrderCursor(t, encoded), &payload); err != nil {
		t.Fatal(err)
	}
	oldFields, _ := json.Marshal([2]string{"", "Client"})
	oldHash := sha256.Sum256(oldFields)
	payload.Fingerprint = hex.EncodeToString(oldHash[:])
	oldPayload, _ := json.Marshal(payload)
	oldCursor := base64.RawURLEncoding.EncodeToString(oldPayload)
	if _, _, err := decodeAdminOrderCursor(oldCursor, filter); !errors.Is(err, ErrInvalidAdminOrderFilter) {
		t.Fatalf("B1 cursor err=%v", err)
	}
}

func changedAdminOrderCursor(t *testing.T, encoded, key string, value any) string {
	t.Helper()
	var payload adminOrderCursorPayload
	if err := json.Unmarshal(decodedAdminOrderCursor(t, encoded), &payload); err != nil {
		t.Fatal(err)
	}
	switch key {
	case "v":
		payload.Version = value.(int)
	case "created_at":
		payload.CreatedAt = value.(string)
	case "id":
		payload.ID = value.(string)
	case "direction":
		payload.Direction = AdminOrderCursorDirection(value.(string))
	default:
		t.Fatalf("unsupported mutation %s", key)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodedAdminOrderCursor(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAdminOrderSearchCanonicalizationAndEscaping(t *testing.T) {
	for _, test := range []struct {
		input, want string
		valid       bool
	}{
		{"  FS  ", "FS", true}, {"   ", "", true}, {"é", "", false},
		{"東京", "東京", true}, {"İx", "İx", true},
		{"a\x00b", "", false}, {strings.Repeat("x", 101), "", false},
	} {
		got, ok := canonicalAdminOrderQuery(test.input)
		if got != test.want || ok != test.valid {
			t.Fatalf("query %q = %q/%t", test.input, got, ok)
		}
	}
	prefix, contains := adminOrderSearchPatterns(`A%_\B`)
	if prefix != `A\%\_\\B%` || contains != `%A\%\_\\B%` {
		t.Fatalf("prefix=%q contains=%q", prefix, contains)
	}
}
