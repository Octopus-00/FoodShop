package passwordtokens

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/auth"
)

type IdentityReader func(context.Context) (Actor, bool)
type Handler struct {
	tokens   *Service
	delivery *DeliveryService
	identity IdentityReader
	limiter  RateLimiter
}

func NewHandler(tokens *Service, delivery *DeliveryService, identity IdentityReader) *Handler {
	return &Handler{tokens: tokens, delivery: delivery, identity: identity, limiter: newMemoryRateLimiter(5, 15*time.Minute)}
}

type RateLimiter interface{ Allow(string) bool }
type memoryRateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[[32]byte][]time.Time
	now    func() time.Time
}

func newMemoryRateLimiter(limit int, window time.Duration) *memoryRateLimiter {
	return &memoryRateLimiter{limit: limit, window: window, hits: make(map[[32]byte][]time.Time), now: time.Now}
}
func (l *memoryRateLimiter) Allow(key string) bool {
	sum := sha256.Sum256([]byte(strings.ToLower(key)))
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	values := l.hits[sum][:0]
	for _, at := range l.hits[sum] {
		if now.Sub(at) < l.window {
			values = append(values, at)
		}
	}
	if len(values) >= l.limit {
		l.hits[sum] = values
		return false
	}
	l.hits[sum] = append(values, now)
	return true
}

type forgotRequest struct {
	Email string `json:"email"`
}
type passwordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (h *Handler) Forgot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var in forgotRequest
	if !decodeStrict(w, r, &in) {
		return
	}
	if h.limiter == nil || h.limiter.Allow(in.Email) {
		h.delivery.Forgot(r.Context(), in.Email)
	}
	w.WriteHeader(202)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Si un compte correspond à cette adresse, un lien a été envoyé."})
}
func (h *Handler) Set(w http.ResponseWriter, r *http.Request)   { h.consume(w, r, true) }
func (h *Handler) Reset(w http.ResponseWriter, r *http.Request) { h.consume(w, r, false) }
func (h *Handler) consume(w http.ResponseWriter, r *http.Request, invitation bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var in passwordRequest
	if !decodeStrict(w, r, &in) {
		return
	}
	var err error
	if invitation {
		err = h.tokens.SetInvitedPassword(r.Context(), in.Token, in.Password)
	} else {
		err = h.tokens.ResetPassword(r.Context(), in.Token, in.Password)
	}
	if errors.Is(err, auth.ErrInvalidPassword) {
		writePasswordError(w, 400, "invalid_password", "Le mot de passe ne respecte pas la politique.")
		return
	}
	if errors.Is(err, ErrInvalidToken) {
		writePasswordError(w, 400, "invalid_or_expired_token", "Lien invalide ou expiré.")
		return
	}
	if err != nil {
		writePasswordError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) AdminInvitation(w http.ResponseWriter, r *http.Request) { h.admin(w, r, true) }
func (h *Handler) AdminReset(w http.ResponseWriter, r *http.Request)      { h.admin(w, r, false) }
func (h *Handler) admin(w http.ResponseWriter, r *http.Request, invitation bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		writePasswordError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	id, ok := passwordCanonicalID(r.PathValue("id"))
	if !ok {
		writePasswordError(w, 400, "invalid_request", "Requête invalide.")
		return
	}
	actor, ok := h.identity(r.Context())
	if !ok {
		writePasswordError(w, 500, "internal_error", "Une erreur interne est survenue.")
		return
	}
	var err error
	if invitation {
		err = h.delivery.AdminInvitation(r.Context(), actor, id)
	} else {
		err = h.delivery.AdminReset(r.Context(), actor, id)
	}
	switch {
	case errors.Is(err, ErrMailDelivery):
		writePasswordError(w, 503, "mail_delivery_failed", "Le message n'a pas pu être livré.")
	case errors.Is(err, ErrTargetNotFound):
		writePasswordError(w, 404, "not_found", "Utilisateur introuvable.")
	case errors.Is(err, ErrTargetInactive), errors.Is(err, ErrPasswordAlreadySet), errors.Is(err, ErrPasswordNotSet):
		writePasswordError(w, 409, "invalid_credential_state", "État du compte incompatible.")
	case errors.Is(err, ErrTargetForbidden), errors.Is(err, ErrIssueForbidden):
		writePasswordError(w, 403, "forbidden", "Accès interdit.")
	case err != nil:
		writePasswordError(w, 500, "internal_error", "Une erreur interne est survenue.")
	default:
		w.WriteHeader(202)
	}
}
func passwordCanonicalID(raw string) (int64, bool) {
	if raw == "" || raw[0] == '0' {
		return 0, false
	}
	v, e := strconv.ParseInt(raw, 10, 64)
	return v, e == nil && v > 0 && strconv.FormatInt(v, 10) == raw
}
func decodeStrict(w http.ResponseWriter, r *http.Request, d any) bool {
	ct := r.Header.Values("Content-Type")
	if len(ct) != 1 {
		writePasswordError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	m, p, e := mime.ParseMediaType(ct[0])
	if e != nil || m != "application/json" || len(p) > 1 || (len(p) == 1 && !strings.EqualFold(p["charset"], "utf-8")) {
		writePasswordError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 16385))
	trim := bytes.TrimSpace(b)
	if len(b) > 16384 {
		writePasswordError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	if e != nil || !utf8.Valid(b) || len(trim) == 0 || trim[0] != '{' || duplicateTopFields(b) {
		writePasswordError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(d) != nil {
		writePasswordError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	var x any
	if dec.Decode(&x) != io.EOF {
		writePasswordError(w, 400, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}
func duplicateTopFields(b []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, e := dec.Token()
	if e != nil || tok != json.Delim('{') {
		return true
	}
	seen := map[string]bool{}
	for dec.More() {
		key, e := dec.Token()
		if e != nil {
			return true
		}
		s, ok := key.(string)
		if !ok || seen[s] {
			return true
		}
		seen[s] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return true
		}
	}
	_, e = dec.Token()
	return e != nil
}
func writePasswordError(w http.ResponseWriter, status int, code, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
