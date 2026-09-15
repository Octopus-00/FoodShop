package passwordtokens

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPasswordHTTPStrictnessAndOpaqueForgot(t *testing.T) {
	store := &deliveryStore{}
	tokens := NewService(store, func(string) (string, error) { return "hash", nil })
	delivery := NewDeliveryService(tokens, finderStub{err: context.Canceled}, &mailStub{}, "http://localhost:4200")
	h := NewHandler(tokens, delivery, nil)
	for _, body := range []string{`{"email":"unknown@example.invalid"}`, `{"email":"bad"}`} {
		r := httptest.NewRequest("POST", "/auth/forgot-password", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Forgot(w, r)
		if w.Code != 202 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code)
		}
	}
	for _, body := range []string{`{"email":"a@b.invalid","email":"b@b.invalid"}`, `{"email":"a@b.invalid","extra":1}`, `{"email":"a@b.invalid"}{}`} {
		r := httptest.NewRequest("POST", "/auth/forgot-password", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Forgot(w, r)
		if w.Code != 400 {
			t.Fatalf("body=%s status=%d", body, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/auth/forgot-password", strings.NewReader(`{"email":"a@b.invalid"}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	h.Forgot(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatal(w.Code)
	}
}

func TestSetAndResetPasswordHTTPSelectExpectedPurpose(t *testing.T) {
	raw, _, err := GenerateSecret()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		handler func(*Handler, http.ResponseWriter, *http.Request)
		purpose Purpose
	}{
		{"set", (*Handler).Set, PurposeInvitation},
		{"reset", (*Handler).Reset, PurposeReset},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &storeStub{}
			service := NewService(store, func(password string) (string, error) {
				if password != "12345678" {
					t.Fatal("password transformed")
				}
				return "hash", nil
			})
			h := NewHandler(service, nil, nil)
			r := httptest.NewRequest("POST", "/auth/password", strings.NewReader(`{"token":"`+raw+`","password":"12345678"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			test.handler(h, w, r)
			if w.Code != http.StatusNoContent || store.consumed.Purpose != test.purpose {
				t.Fatalf("status=%d purpose=%q", w.Code, store.consumed.Purpose)
			}
		})
	}
}
