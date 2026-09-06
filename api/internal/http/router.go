// Ce fichier relie les chemins HTTP aux handlers du package http de FoodShop.
// Ce package interne est importé sous l’alias apihttp dans api/cmd/server/main.go.
package http

// net/http est la bibliothèque standard ; le nom http désigne cet import dans ce fichier.
import (
	"net/http"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/products"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/subcategories"
)

// NewRouter reçoit le handler assemblé par api/cmd/server/main.go.
// Elle retourne un *http.ServeMux : pointeur vers un routeur de la bibliothèque standard.
// Ce type satisfait l’interface http.Handler grâce à sa méthode ServeHTTP.
// Le middleware est injecté déjà construit : le routeur ne connaît ni la
// configuration des cookies ni les services et connexions PostgreSQL.
func NewRouter(
	authHandler *auth.Handler,
	categoryHandler *categories.Handler,
	subcategoryHandler *subcategories.Handler,
	productHandler *products.Handler,
	promotionHandler *promotions.Handler,
	orderHandler *orders.Handler,
	requireAuthentication func(http.Handler) http.Handler,
	requireMutationAuthentication func(http.Handler) http.Handler,
) *http.ServeMux {
	// := crée mux et lui affecte le routeur vide retourné par NewServeMux.
	// Le point sélectionne une fonction du package, puis une méthode sur mux ci-dessous.
	mux := http.NewServeMux()
	// La santé du serveur et la connexion restent accessibles sans session.

	// HandleFunc associe une méthode et un chemin à une fonction ; aucun handler n’est exécuté ici.
	// HealthHandler est définie dans api/internal/http/health.go.
	// Le motif GET accepte aussi HEAD selon net/http ; POST recevra 405 Method Not Allowed.
	mux.HandleFunc("GET /health", HealthHandler)

	// Le motif impose POST ; ServeMux fournit 405 et Allow pour les autres méthodes.
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	// Logout révoque directement : une session expirée doit aussi pouvoir
	// nettoyer son cookie. Aucun RequireAuthentication sur cette route POST.
	mux.HandleFunc("POST /auth/logout", authHandler.Logout)

	// Seule l'identité courante exige une session validée avant le handler Me.
	// Le motif GET inclut HEAD : cette méthode traverse aussi le middleware.
	mux.Handle("GET /auth/me", requireAuthentication(http.HandlerFunc(authHandler.Me)))

	// Checkout modifie l'état : le middleware valide donc la session et la
	// preuve CSRF, puis place l'identité dans le contexte. Les rôles USER,
	// EMPLOYEE et ADMIN atteignent tous le Service, seul responsable du métier.
	mux.Handle("POST /orders/checkout",
		requireMutationAuthentication(http.HandlerFunc(orderHandler.Checkout)))

	// Le Router reçoit le handler métier déjà assemblé : il ne connaît ni pool,
	// ni repository, ni service. GET valide la session sans exiger de preuve CSRF.
	mux.Handle("GET /admin/categories",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.List))))

	// Les mutations valident session puis CSRF avant l'autorisation ADMIN.
	// RequireAdmin peut ainsi se limiter à l'Identity déposée dans le contexte.
	mux.Handle("POST /admin/categories",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.Create))))
	mux.Handle("PUT /admin/categories/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.Update))))
	mux.Handle("DELETE /admin/categories/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.Delete))))

	// Les sous-catégories réutilisent les mêmes garanties : GET vérifie la
	// session et le rôle, tandis que les mutations vérifient aussi le CSRF
	// avant RequireAdmin.
	mux.Handle("GET /admin/subcategories",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.List))))
	mux.Handle("POST /admin/subcategories",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.Create))))
	mux.Handle("PUT /admin/subcategories/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.Update))))
	mux.Handle("DELETE /admin/subcategories/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.Delete))))

	// Les lectures Products authentifient puis autorisent ADMIN sans CSRF. Les
	// mutations réutilisent le middleware qui valide session et CSRF, actualise
	// l'activité, place l'identité dans le contexte, puis laisse RequireAdmin
	// contrôler le rôle avant le Handler.
	mux.Handle("GET /admin/products",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.List))))
	mux.Handle("POST /admin/products",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.Create))))
	mux.Handle("GET /admin/products/{id}",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.GetByID))))
	mux.Handle("PUT /admin/products/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.Update))))
	mux.Handle("DELETE /admin/products/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.Delete))))
	// Les deux opérations image sont des mutations : session, CSRF et rôle ADMIN
	// sont vérifiés avant que le Handler multipart puisse produire un effet.
	mux.Handle("PUT /admin/products/{id}/image",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ReplaceImage))))
	mux.Handle("DELETE /admin/products/{id}/image",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.RemoveImage))))
	// La lecture reste privée mais ne modifie aucun état : authentification et
	// rôle ADMIN suffisent, sans preuve CSRF.
	mux.Handle("GET /admin/products/{id}/image",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.GetImage))))

	// Lire une promotion ne modifie aucun état et n'exige donc pas de preuve
	// CSRF. PUT et DELETE passent par MutationAuthentication : session, CSRF et
	// identité sont validés avant que RequireAdmin contrôle le rôle.
	mux.Handle("GET /admin/products/{id}/promotion",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.GetByProductID))))
	mux.Handle("PUT /admin/products/{id}/promotion",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.Upsert))))
	mux.Handle("DELETE /admin/products/{id}/promotion",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.DeleteByProductID))))

	// return transmet le routeur à l’appelant, qui le donne au serveur HTTP.
	return mux
}
