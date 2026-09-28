package contact

import (
	"bytes"
	"context"
	"encoding/json"
	"foodshop/api/internal/clientip"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/ratelimit"
)

const maxBodyBytes = 16 * 1024

type Sender interface {
	SendContactMessage(context.Context, Message) error
}

type Handler struct {
	sender   Sender
	limiter  ratelimit.Limiter
	clientIP clientip.Resolver
}

func NewHandler(sender Sender, resolvers ...clientip.Resolver) *Handler {
	resolver := clientip.NewResolver(nil)
	if len(resolvers) > 0 {
		resolver = resolvers[0]
	}
	return &Handler{sender: sender, limiter: ratelimit.NewMemory(3, 15*time.Minute), clientIP: resolver}
}

// Send applies the public Contact pipeline in a fixed order: consume the IP
// quota, decode a bounded strict JSON object, validate it, then attempt SMTP
// delivery. A rejected request therefore never reaches the Mailer.
func (h *Handler) Send(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// The resolver turns the trusted network boundary into a stable client key;
	// the Contact policy allows three attempts in each fifteen-minute window.
	if h.limiter != nil && !h.limiter.Allow(h.clientIP.Key(r)) {
		writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Trop de demandes. Réessayez plus tard.")
		return
	}
	var input Input
	if !decodeStrict(w, r, &input) {
		return
	}
	message, err := Validate(input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Les données du formulaire sont invalides.")
		return
	}
	if h.sender == nil || h.sender.SendContactMessage(r.Context(), message) != nil {
		// SMTP and recipient details are deliberately collapsed into one neutral
		// public failure; the transport cause never enters the HTTP response.
		writeError(w, http.StatusServiceUnavailable, "mail_delivery_failed", "Le message n'a pas pu être envoyé. Réessayez plus tard.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Votre message a bien été envoyé."})
}

func decodeStrict(w http.ResponseWriter, r *http.Request, destination any) bool {
	values := r.Header.Values("Content-Type")
	if len(values) != 1 {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	mediaType, parameters, err := mime.ParseMediaType(values[0])
	if err != nil || mediaType != "application/json" || len(parameters) > 1 || (len(parameters) == 1 && !strings.EqualFold(parameters["charset"], "utf-8")) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	// Reading one byte beyond the limit distinguishes an exactly full valid body
	// from an oversized one without buffering an unbounded public request.
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	trimmed := bytes.TrimSpace(body)
	if len(body) > maxBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	if err != nil || !utf8.Valid(body) || len(trimmed) == 0 || trimmed[0] != '{' || duplicateTopFields(body) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request", "Requête invalide.")
		return false
	}
	return true
}

func duplicateTopFields(body []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(body))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return true
	}
	seen := make(map[string]bool)
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return true
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			return true
		}
		seen[name] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return true
		}
	}
	_, err = decoder.Token()
	return err != nil
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
