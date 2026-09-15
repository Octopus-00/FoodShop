package contact

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net"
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
	sender  Sender
	limiter ratelimit.Limiter
}

func NewHandler(sender Sender) *Handler {
	return &Handler{sender: sender, limiter: ratelimit.NewMemory(3, 15*time.Minute)}
}

func (h *Handler) Send(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if h.limiter != nil && !h.limiter.Allow(remoteKey(r.RemoteAddr)) {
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
		writeError(w, http.StatusServiceUnavailable, "mail_delivery_failed", "Le message n'a pas pu être envoyé. Réessayez plus tard.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Votre message a bien été envoyé."})
}

func remoteKey(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil && host != "" {
		return host
	}
	if remoteAddr == "" {
		return "unknown"
	}
	return remoteAddr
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
