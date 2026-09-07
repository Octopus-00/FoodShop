package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxSettingsBody     = 16 * 1024
	maxLogoRequest      = storageRequestLimit
	storageRequestLimit = 5*1024*1024 + 64*1024
)

type SellerService interface {
	Get(context.Context) (SellerSettings, error)
	Update(context.Context, UpdateSellerSettingsInput) (SellerSettings, error)
	ReplaceLogo(context.Context, io.Reader) (SellerSettings, error)
	RemoveLogo(context.Context) (SellerSettings, error)
	GetLogo(context.Context) (LogoImage, error)
}

type Handler struct{ service SellerService }

func NewHandler(service SellerService) *Handler { return &Handler{service: service} }

type sellerDTO struct {
	LegalName  string  `json:"legal_name"`
	Address    string  `json:"address"`
	PostalCode string  `json:"postal_code"`
	Locality   string  `json:"locality"`
	Country    string  `json:"country"`
	UID        *string `json:"uid"`
	VATNumber  *string `json:"vat_number"`
	Email      string  `json:"email"`
	Phone      string  `json:"phone"`
	HasLogo    bool    `json:"has_logo"`
	LogoURL    *string `json:"logo_url"`
	UpdatedAt  string  `json:"updated_at"`
}

type updateSellerDTO struct {
	LegalName         string  `json:"legal_name"`
	Address           string  `json:"address"`
	PostalCode        string  `json:"postal_code"`
	Locality          string  `json:"locality"`
	Country           string  `json:"country"`
	UID               *string `json:"uid"`
	VATNumber         *string `json:"vat_number"`
	Email             string  `json:"email"`
	Phone             string  `json:"phone"`
	ExpectedUpdatedAt string  `json:"expected_updated_at"`
}

func toDTO(settings SellerSettings) sellerDTO {
	var logoURL *string
	if settings.LogoPath != nil {
		value := "/admin/settings/seller/logo"
		logoURL = &value
	}
	return sellerDTO{LegalName: settings.LegalName, Address: settings.Address, PostalCode: settings.PostalCode,
		Locality: settings.Locality, Country: settings.Country, UID: settings.UID, VATNumber: settings.VATNumber,
		Email: settings.Email, Phone: settings.Phone, HasLogo: settings.LogoPath != nil, LogoURL: logoURL,
		UpdatedAt: settings.UpdatedAt.UTC().Format(time.RFC3339Nano)}
}

func (handler *Handler) Get(w http.ResponseWriter, r *http.Request) {
	settings, err := handler.service.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Impossible de charger les paramètres.")
		return
	}
	writeJSON(w, http.StatusOK, toDTO(settings))
}

func (handler *Handler) Update(w http.ResponseWriter, r *http.Request) {
	var request updateSellerDTO
	if !decodeStrictJSON(w, r, &request) {
		return
	}
	expected, err := time.Parse(time.RFC3339Nano, request.ExpectedUpdatedAt)
	if err != nil {
		writeInvalid(w)
		return
	}
	updated, err := handler.service.Update(r.Context(), UpdateSellerSettingsInput{LegalName: request.LegalName, Address: request.Address,
		PostalCode: request.PostalCode, Locality: request.Locality, Country: request.Country, UID: request.UID, VATNumber: request.VATNumber,
		Email: request.Email, Phone: request.Phone, ExpectedUpdatedAt: expected})
	if err != nil {
		handlerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(updated))
}

func (handler *Handler) ReplaceLogo(w http.ResponseWriter, r *http.Request) {
	mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || parameters["boundary"] == "" {
		writeError(w, 415, "unsupported_media_type", "Content-Type multipart/form-data requis.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLogoRequest)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, 415, "unsupported_media_type", "Content-Type multipart/form-data requis.")
		return
	}
	part, err := reader.NextPart()
	if err != nil {
		writeMultipartError(w, err)
		return
	}
	if part.FormName() != "file" || !safeUploadFilename(part.Header.Get("Content-Disposition")) {
		part.Close()
		writeInvalid(w)
		return
	}
	data, readErr := io.ReadAll(part)
	closeErr := part.Close()
	if readErr != nil || closeErr != nil {
		writeMultipartError(w, readErr)
		return
	}
	extra, nextErr := reader.NextPart()
	if extra != nil {
		extra.Close()
		writeInvalid(w)
		return
	}
	if nextErr != io.EOF {
		writeMultipartError(w, nextErr)
		return
	}
	updated, err := handler.service.ReplaceLogo(r.Context(), bytes.NewReader(data))
	if err != nil {
		handlerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toDTO(updated))
}

// safeUploadFilename refuse les formes de chemin avant que Part.FileName ne
// réduise éventuellement le nom à sa base. Le nom accepté reste informatif :
// le stockage génère toujours lui-même une clé opaque.
func safeUploadFilename(disposition string) bool {
	_, parameters, err := mime.ParseMediaType(disposition)
	filename := parameters["filename"]
	return err == nil && filename != "" && filename != "." && filename != ".." &&
		!strings.ContainsAny(filename, `/\x00\\`)
}

func (handler *Handler) RemoveLogo(w http.ResponseWriter, r *http.Request) {
	if _, err := handler.service.RemoveLogo(r.Context()); err != nil {
		handlerError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (handler *Handler) GetLogo(w http.ResponseWriter, r *http.Request) {
	image, err := handler.service.GetLogo(r.Context())
	if errors.Is(err, ErrSellerSettingsNotFound) {
		writeError(w, 404, "not_found", "Logo introuvable.")
		return
	}
	if err != nil {
		handlerError(w, err)
		return
	}
	defer image.Close()
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", image.ETag)
	w.Header().Set("Content-Type", image.ContentType)
	if strings.TrimSpace(r.Header.Get("If-None-Match")) == image.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, image.Content)
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "unsupported_media_type", "Content-Type application/json requis.")
		return false
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxSettingsBody+1))
	if len(payload) > maxSettingsBody {
		writeError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
		return false
	}
	trimmed := bytes.TrimSpace(payload)
	if err != nil || !utf8.Valid(payload) || len(trimmed) == 0 || trimmed[0] != '{' {
		writeInvalid(w)
		return false
	}
	if duplicateJSON(payload) {
		writeInvalid(w)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil {
		writeInvalid(w)
		return false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		writeInvalid(w)
		return false
	}
	return true
}

func duplicateJSON(payload []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return true
	}
	seen := map[string]bool{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return true
		}
		key, ok := keyToken.(string)
		if !ok || seen[key] {
			return true
		}
		seen[key] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return true
		}
	}
	_, err = decoder.Token()
	return err != nil
}

func handlerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidSellerSettings):
		writeError(w, 422, "invalid_seller_settings", "Paramètres vendeur invalides.")
	case errors.Is(err, ErrStaleSellerSettings):
		writeError(w, 409, "stale_seller_settings", "Ces paramètres ont été modifiés entre-temps.")
	default:
		writeError(w, 500, "internal_error", "Une erreur interne est survenue.")
	}
}
func writeMultipartError(w http.ResponseWriter, err error) {
	var maximum *http.MaxBytesError
	if errors.As(err, &maximum) {
		writeError(w, 413, "payload_too_large", "Corps de requête trop volumineux.")
	} else {
		writeInvalid(w)
	}
}
func writeInvalid(w http.ResponseWriter) { writeError(w, 400, "invalid_request", "Requête invalide.") }
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
