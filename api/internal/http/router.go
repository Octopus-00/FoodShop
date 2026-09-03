// Ce fichier relie les chemins HTTP aux handlers du package http de FoodShop.
// Ce package interne est importé sous l’alias apihttp dans api/cmd/server/main.go.
package http

// net/http est la bibliothèque standard ; le nom http désigne cet import dans ce fichier.
import "net/http"

// NewRouter, appelée par api/cmd/server/main.go, ne reçoit aucun argument.
// Elle retourne un *http.ServeMux : pointeur vers un routeur de la bibliothèque standard.
// Ce type satisfait l’interface http.Handler grâce à sa méthode ServeHTTP.
func NewRouter() *http.ServeMux {
	// := crée mux et lui affecte le routeur vide retourné par NewServeMux.
	// Le point sélectionne une fonction du package, puis une méthode sur mux ci-dessous.
	mux := http.NewServeMux()

	// HandleFunc associe une méthode et un chemin à une fonction ; aucun handler n’est exécuté ici.
	// HealthHandler est définie dans api/internal/http/health.go.
	// Le motif GET accepte aussi HEAD selon net/http ; POST recevra 405 Method Not Allowed.
	mux.HandleFunc("GET /health", HealthHandler)

	// return transmet le routeur à l’appelant, qui le donne à http.ListenAndServe.
	return mux
}
