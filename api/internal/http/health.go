// Réponse de santé HTTP minimale de FoodShop, sans requête vers PostgreSQL.
// Le package http partage ses déclarations avec api/internal/http/router.go.
package http

// Imports standards : encoding/json sérialise les valeurs ; net/http définit les types HTTP.
import (
	"encoding/json"
	"net/http"
)

// type déclare HealthResponse ; struct regroupe les champs de la réponse.
// La majuscule rend le type et son champ accessibles hors du package.
type HealthResponse struct {
	// Status est une string. Le tag entre accents graves indique au sérialiseur JSON
	// d’utiliser la clé "status", sans changer le nom Go du champ.
	Status string `json:"status"`
}

// HealthHandler est enregistrée par NewRouter dans api/internal/http/router.go.
// func déclare la fonction ; elle ne retourne aucune valeur.
// w est la réponse à écrire : http.ResponseWriter est une interface (Header, Write, WriteHeader).
// r est un *http.Request, pointeur vers la requête reçue, évitant de copier sa structure.
// Ce handler n’utilise pas r ; le routeur gère le filtrage des méthodes et chemins.
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	// Appels chaînés : Header retourne les en-têtes, puis Set renseigne le type de contenu.
	// Ils sont préparés avant l’écriture du corps de la réponse.
	w.Header().Set("Content-Type", "application/json")

	// NewEncoder reçoit w comme destination ; Encode écrit la structure en JSON avec un saut de ligne.
	// HealthResponse{Status: "ok"} est un littéral de structure avec un champ nommé.
	// La première écriture produit implicitement le statut 200, faute de WriteHeader explicite.
	// Encode retourne une erreur éventuelle, actuellement ignorée par ce code.
	json.NewEncoder(w).Encode(HealthResponse{
		Status: "ok",
	})
}
