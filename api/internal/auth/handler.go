package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"foodshop/api/internal/sessions"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"strconv"
	"unicode/utf8"
)

// Authenticator décrit le besoin HTTP ; *Service (service.go) satisfait cette
// interface. Le Handler traduit HTTP, le Service décide, le Repository lit SQL.
type Authenticator interface {
	Authenticate(ctx context.Context, email, password string) (AuthenticatedUser, error)
}

// Handler reçoit son service par injection, ce qui permet les tests sans réseau.
// SessionCreator prépare et persiste la session ; auth vérifie les identifiants.
// Deux dépendances distinctes permettent de tester chaque échec séparément.
type SessionCreator interface {
	Create(context.Context, int64) (sessions.CreatedSession, error)
}

// SessionRevoker décrit uniquement la révocation protégée nécessaire à Logout.
type SessionRevoker interface {
	RevokeWithCSRF(context.Context, string, string) error
}

// SessionManager compose les besoins du Handler : Create pour Login, RevokeWithCSRF
// pour Logout. Ce contrat reste plus petit que sessions.Service :
// il n'expose ni Validate ni les détails de persistance PostgreSQL.
type SessionManager interface {
	SessionCreator
	SessionRevoker
}

// CookieConfig est sûre par défaut. LocalHTTP doit être activé explicitement,
// jamais déduit du protocole de la requête. Il change aussi le nom du cookie,
// car un cookie __Host- exige Secure, Path=/ et aucun Domain.
type CookieConfig struct{ LocalHTTP bool }

// Name centralise le nom partagé par Login et le middleware, sans repli implicite
// vers le cookie local. La configuration vide conserve le nom sécurisé.
func (c CookieConfig) Name() string {
	if c.LocalHTTP {
		return "foodshop_session"
	}
	return "__Host-foodshop_session"
}

// CSRFName centralise le nom du cookie lisible par le frontend.
func (c CookieConfig) CSRFName() string {
	if c.LocalHTTP {
		return "foodshop_csrf"
	}
	return "__Host-foodshop_csrf"
}

type Handler struct {
	auth     Authenticator
	sessions SessionManager
	cookie   CookieConfig
}

func NewHandler(auth Authenticator, creator SessionManager, cookie CookieConfig) *Handler {
	return &Handler{auth: auth, sessions: creator, cookie: cookie}
}

const maxLoginBody = 16 * 1024

// DTO d'entrée : les tags json nomment les champs du protocole.
// Les valeurs absentes ou null deviennent vides et sont refusées à la validation.
type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// DTO de sortie : seuls ces champs peuvent quitter le Handler.
// ID est une chaîne pour préserver les BIGINT dans les clients JavaScript.
type loginUser struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	Role         string `json:"role"`
	CustomerType string `json:"customer_type"`
}
type loginResponse struct {
	User loginUser `json:"user"`
}
type loginError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type loginErrorResponse struct {
	Error loginError `json:"error"`
}

// Login sera enregistré comme POST /auth/login dans le futur ServeMux.
// w représente la réponse ; r est un pointeur vers la requête reçue.
// Le cookie et le succès ne sont écrits qu’après persistance de la session.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	// Ces headers précèdent tout WriteHeader, y compris pour les erreurs.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// ParseMediaType accepte les paramètres, par exemple charset=utf-8.
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeLoginError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json requis.")
		return
	}
	// Lire au plus limite+1 borne la mémoire et détecte le dépassement réel,
	// même sans Content-Length ou si le JSON contient une erreur au premier octet.
	// Décoder directement pourrait s'arrêter avant d'atteindre la limite.
	body, err := io.ReadAll(io.LimitReader(r.Body, maxLoginBody+1))
	if len(body) > maxLoginBody {
		writeLoginError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Corps de requête trop volumineux.")
		return
	}
	if err != nil || !utf8.Valid(body) {
		invalidLoginRequest(w)
		return
	}
	// Decoder remplit le DTO ; DisallowUnknownFields refuse les champs inconnus.
	// Un pointeur nil permet de reconnaître l'objet JSON null, qui n'est pas admis.
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var input *loginRequest
	if err := decoder.Decode(&input); err != nil || input == nil {
		invalidLoginRequest(w)
		return
	}
	// Une seconde lecture doit atteindre EOF : ni second objet ni suffixe invalide.
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		invalidLoginRequest(w)
		return
	}
	// net/mail vérifie la syntaxe. Exiger l'adresse exacte exclut nom d'affichage
	// et espaces périphériques sans changer silencieusement l'email ni sa casse.
	address, err := mail.ParseAddress(input.Email)
	if input.Email == "" || utf8.RuneCountInString(input.Email) > 255 || err != nil || address.Address != input.Email ||
		len(input.Password) == 0 || len(input.Password) > 1024 {
		invalidLoginRequest(w)
		return
	}
	// r.Context transmet annulation et délai au service. Aucun TrimSpace du password.
	user, err := h.auth.Authenticate(r.Context(), input.Email, input.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		writeLoginError(w, http.StatusUnauthorized, "invalid_credentials", "Email ou mot de passe incorrect.")
		return
	}
	if err != nil {
		// Aucun détail du service ou du décodeur n'est copié dans la réponse publique.
		writeLoginError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	// L'ID vient exclusivement du résultat authentifié, jamais du JSON d'entrée.
	created, err := h.sessions.Create(r.Context(), user.ID)
	if err != nil {
		writeLoginError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	secure := !h.cookie.LocalHTTP
	// Les deux cookies sont préparés uniquement après Create réussi, avant toute
	// écriture de réponse. Aucun appel externe ne sépare leurs émissions.
	// Secure impose HTTPS en production ; __Host- exige aussi Path=/ sans Domain.
	// SameSite=Lax ne remplace pas la vérification CSRF des requêtes mutantes.
	// Expires vient du service pour les deux cookies, sans MaxAge recalculé.
	sessionCookie := &http.Cookie{Name: h.cookie.Name(), Value: created.Token, Path: "/",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, Expires: created.ExpiresAt}
	// La session reste inaccessible à JavaScript. Angular pourra lire le cookie
	// CSRF pour alimenter X-CSRF-Token ; aucun des deux secrets ne va dans le JSON.
	csrfCookie := &http.Cookie{Name: h.cookie.CSRFName(), Value: created.CSRFToken, Path: "/",
		HttpOnly: false, Secure: secure, SameSite: http.SameSiteLaxMode, Expires: created.ExpiresAt}
	http.SetCookie(w, sessionCookie)
	http.SetCookie(w, csrfCookie)
	writeLoginJSON(w, http.StatusOK, loginResponse{User: loginUser{
		ID: strconv.FormatInt(user.ID, 10), Email: user.Email, FirstName: user.FirstName,
		LastName: user.LastName, Role: user.Role, CustomerType: user.CustomerType,
	}})
}

// Les erreurs génériques évitent de révéler les données reçues ou l'état du compte.
func invalidLoginRequest(w http.ResponseWriter) {
	writeLoginError(w, http.StatusBadRequest, "invalid_request", "Requête de connexion invalide.")
}
func writeLoginError(w http.ResponseWriter, status int, code, message string) {
	writeLoginJSON(w, status, loginErrorResponse{Error: loginError{Code: code, Message: message}})
}
func writeLoginJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	// Les DTO ne contiennent que des chaînes sérialisables. Une erreur d'écriture
	// réseau après l'envoi du statut ne peut pas être remplacée par un second statut.
	_ = json.NewEncoder(w).Encode(value)
}
