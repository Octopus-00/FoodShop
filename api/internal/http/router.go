// Ce fichier relie les chemins HTTP aux handlers du package http de FoodShop.
// Ce package interne est importé sous l’alias apihttp dans api/cmd/server/main.go.
package http

// net/http est la bibliothèque standard ; le nom http désigne cet import dans ce fichier.
import (
	"net/http"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/claims"
	"foodshop/api/internal/companies"
	"foodshop/api/internal/contact"
	"foodshop/api/internal/dashboard"
	"foodshop/api/internal/deliverydays"
	"foodshop/api/internal/deliveryexceptions"
	"foodshop/api/internal/invoices"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/packaging"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/products"
	"foodshop/api/internal/profile"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/schedule"
	"foodshop/api/internal/settings"
	"foodshop/api/internal/shopexceptions"
	"foodshop/api/internal/stock"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/users"
)

// ApplicationHandlers regroupe les frontières optionnelles ajoutées après le
// noyau historique de NewRouter.
type ApplicationHandlers struct {
	Contact            *contact.Handler
	Claims             *claims.Handler
	Dashboard          *dashboard.Handler
	Stock              *stock.Handler
	Users              *users.AdminHandler
	Companies          *companies.Handler
	EmployeeCompanies  *companies.EmployeeCompaniesHandler
	Settings           *settings.Handler
	Schedule           *schedule.Handler
	DeliveryDays       *deliverydays.Handler
	DeliveryExceptions *deliveryexceptions.Handler
	ShopExceptions     *shopexceptions.Handler
	Invoices           *invoices.Handler
	// ClientInvoices reste une frontière dédiée malgré son transport dans ce
	// groupe optionnel de handlers assemblé par main.
	ClientInvoices *invoices.ClientHandler
	Profile        *profile.Handler
	Shop           *orders.ShopStatusHandler
	Packaging      *packaging.Handler
	Passwords      *passwordtokens.Handler
	Infrastructure InfrastructureHandler
}

// InfrastructureHandler reste sans auth métier : ses routes sont réservées au
// réseau privé et bloquées par la frontière Caddy publique.
type InfrastructureHandler interface {
	Ready(http.ResponseWriter, *http.Request)
	Metrics(http.ResponseWriter, *http.Request)
	RegisterPProf(*http.ServeMux)
}

// AdminHandlers conserve la compatibilité des appels existants.
type AdminHandlers = ApplicationHandlers

// NewRouter reçoit le handler assemblé par api/cmd/server/main.go.
// Elle retourne un *http.ServeMux : pointeur vers un routeur de la bibliothèque standard.
// Ce type satisfait l’interface http.Handler grâce à sa méthode ServeHTTP.
// Le middleware est injecté déjà construit : le routeur ne connaît ni la
// configuration des cookies ni les services et connexions PostgreSQL.
func NewRouter(
	authHandler *auth.Handler,
	catalogHandler *catalog.Handler,
	categoryHandler *categories.Handler,
	subcategoryHandler *subcategories.Handler,
	productHandler *products.Handler,
	promotionHandler *promotions.Handler,
	orderHandler *orders.Handler,
	requireAuthentication func(http.Handler) http.Handler,
	requireMutationAuthentication func(http.Handler) http.Handler,
	applicationHandlers ...ApplicationHandlers,
) *http.ServeMux {
	// := crée mux et lui affecte le routeur vide retourné par NewServeMux.
	// Le point sélectionne une fonction du package, puis une méthode sur mux ci-dessous.
	mux := http.NewServeMux()
	// Dans le ServeMux moderne, méthode, chemin et jokers {id} appartiennent au
	// pattern. Le motif le plus spécifique gagne : une route statique comme
	// /admin/products/export reste distincte de /admin/products/{id}. Après le
	// match, le handler récupère la valeur du joker avec Request.PathValue.
	// La santé du serveur et la connexion restent accessibles sans session.

	// HandleFunc associe une méthode et un chemin à une fonction ; aucun handler n’est exécuté ici.
	// HealthHandler est définie dans api/internal/http/health.go.
	// Le motif GET accepte aussi HEAD selon net/http ; POST recevra 405 Method Not Allowed.
	mux.HandleFunc("GET /health", HealthHandler)
	if len(applicationHandlers) > 0 && applicationHandlers[0].Infrastructure != nil {
		infrastructure := applicationHandlers[0].Infrastructure
		mux.HandleFunc("GET /ready", infrastructure.Ready)
		mux.HandleFunc("GET /metrics/runtime", infrastructure.Metrics)
		infrastructure.RegisterPProf(mux)
	}

	// Le motif impose POST ; ServeMux fournit 405 et Allow pour les autres méthodes.
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	// Logout révoque directement : une session expirée doit aussi pouvoir
	// nettoyer son cookie. Aucun RequireAuthentication sur cette route POST.
	mux.HandleFunc("POST /auth/logout", authHandler.Logout)
	if len(applicationHandlers) > 0 && applicationHandlers[0].Contact != nil {
		mux.HandleFunc("GET /contact/captcha", applicationHandlers[0].Contact.Captcha)
		mux.HandleFunc("POST /contact", applicationHandlers[0].Contact.Send)
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Passwords != nil {
		passwords := applicationHandlers[0].Passwords
		mux.HandleFunc("POST /auth/forgot-password", passwords.Forgot)
		mux.HandleFunc("POST /auth/set-password", passwords.Set)
		mux.HandleFunc("POST /auth/reset-password", passwords.Reset)
	}

	// Seule l'identité courante exige une session validée avant le handler Me.
	// Le motif GET inclut HEAD : cette méthode traverse aussi le middleware.
	mux.Handle("GET /auth/me", requireAuthentication(http.HandlerFunc(authHandler.Me)))
	if len(applicationHandlers) > 0 && applicationHandlers[0].Profile != nil {
		mux.Handle("GET /profile",
			requireAuthentication(http.HandlerFunc(applicationHandlers[0].Profile.Get)))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].EmployeeCompanies != nil {
		mux.Handle("GET /shop/employee-companies",
			requireAuthentication(http.HandlerFunc(applicationHandlers[0].EmployeeCompanies.List)))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Shop != nil {
		mux.Handle("GET /shop/company-status",
			requireAuthentication(http.HandlerFunc(applicationHandlers[0].Shop.Get)))
	}

	// Checkout modifie l'état : le middleware valide donc la session et la
	// preuve CSRF, puis place l'identité dans le contexte. Les rôles USER,
	// EMPLOYEE et ADMIN atteignent tous le Service, seul responsable du métier.
	mux.Handle("POST /orders/checkout",
		requireMutationAuthentication(http.HandlerFunc(orderHandler.Checkout)))
	mux.Handle("GET /orders",
		requireAuthentication(http.HandlerFunc(orderHandler.ListMyOrders)))
	mux.Handle("GET /orders/{id}",
		requireAuthentication(http.HandlerFunc(orderHandler.GetMyOrder)))
	if len(applicationHandlers) > 0 && applicationHandlers[0].ClientInvoices != nil {
		handler := applicationHandlers[0].ClientInvoices
		mux.Handle("GET /orders/{id}/invoice", requireAuthentication(http.HandlerFunc(handler.Get)))
		mux.Handle("GET /orders/{id}/invoice/logo", requireAuthentication(http.HandlerFunc(handler.GetLogo)))
		mux.Handle("GET /orders/{id}/invoice/pdf", requireAuthentication(http.HandlerFunc(handler.DownloadPDF)))
	}

	// La liste des commandes est une projection en lecture seule. Le middleware
	// authentifie d'abord la session, puis RequireAdmin refuse tout autre rôle.
	mux.Handle("GET /admin/orders",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.ListAdminOrders))))
	mux.Handle("GET /admin/orders/{id}",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.GetAdminOrder))))
	mux.Handle("POST /admin/orders/{id}/validate",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.ValidateAdminOrder))))
	mux.Handle("POST /admin/orders/{id}/mark-paid",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.MarkAdminOrderPaid))))
	mux.Handle("POST /admin/orders/{id}/start-preparation",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.StartAdminOrderPreparation))))
	mux.Handle("POST /admin/orders/{id}/start-delivery",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.StartAdminOrderDelivery))))
	mux.Handle("POST /admin/orders/{id}/mark-delivered",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.MarkAdminOrderDelivered))))
	mux.Handle("POST /admin/orders/{id}/cancel",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.CancelAdminOrder))))
	if len(applicationHandlers) > 0 && applicationHandlers[0].Packaging != nil {
		handler := applicationHandlers[0].Packaging
		mux.Handle("GET /admin/packaging-types",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.ListActive))))
		mux.Handle("GET /admin/companies/{companyId}/packaging-balance",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Balance))))
		mux.Handle("GET /admin/companies/{companyId}/packaging-movements",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Movements))))
		mux.Handle("POST /admin/companies/{companyId}/packaging-movements",
			requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.CreateMovement))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Invoices != nil {
		mux.Handle("GET /admin/orders/{id}/invoice",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Invoices.Get))))
		mux.Handle("GET /admin/orders/{id}/invoice/logo",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Invoices.GetLogo))))
		mux.Handle("POST /admin/orders/{id}/invoice/pdf",
			requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Invoices.GeneratePDF))))
		mux.Handle("GET /admin/orders/{id}/invoice/pdf",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Invoices.DownloadPDF))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Claims != nil {
		handler := applicationHandlers[0].Claims
		mux.Handle("GET /admin/claims", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.List))))
		mux.Handle("POST /admin/claims", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Create))))
		mux.Handle("GET /admin/claims/{id}", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Get))))
		mux.Handle("POST /admin/claims/{id}/accept", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Accept))))
		mux.Handle("POST /admin/claims/{id}/refuse", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Refuse))))
		mux.Handle("POST /admin/replacements/{id}/prepare", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.PrepareReplacement))))
		mux.Handle("POST /admin/replacements/{id}/deliver", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.DeliverReplacement))))
	}
	mux.Handle("POST /admin/orders/{id}/items",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.AddAdminOrderItem))))
	mux.Handle("PATCH /admin/orders/{id}/items/{itemID}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.UpdateAdminOrderItem))))
	mux.Handle("DELETE /admin/orders/{id}/items/{itemID}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(orderHandler.RemoveAdminOrderItem))))
	if len(applicationHandlers) > 0 && applicationHandlers[0].Dashboard != nil {
		mux.Handle("GET /admin/dashboard",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Dashboard.Get))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Stock != nil {
		mux.Handle("GET /admin/stock",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Stock.List))))
		mux.Handle("GET /admin/stock/movements",
			requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Stock.ListMovements))))
		mux.Handle("POST /admin/stock/{productID}/adjust",
			requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Stock.Adjust))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Users != nil {
		mux.Handle("GET /admin/users", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Users.List))))
		mux.Handle("POST /admin/users", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Users.Create))))
		mux.Handle("GET /admin/users/{id}", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Users.Get))))
		mux.Handle("PUT /admin/users/{id}", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Users.Update))))
		mux.Handle("POST /admin/users/{id}/deactivate", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Users.Deactivate))))
		mux.Handle("POST /admin/users/{id}/activate", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Users.Activate))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Passwords != nil {
		passwords := applicationHandlers[0].Passwords
		mux.Handle("POST /admin/users/{id}/password-invitation", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(passwords.AdminInvitation))))
		mux.Handle("POST /admin/users/{id}/password-reset", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(passwords.AdminReset))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Companies != nil {
		mux.Handle("GET /admin/companies", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.List))))
		mux.Handle("POST /admin/companies", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.Create))))
		mux.Handle("GET /admin/companies/{id}", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.Get))))
		mux.Handle("PUT /admin/companies/{id}", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.Update))))
		mux.Handle("POST /admin/companies/{id}/deactivate", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.Deactivate))))
		mux.Handle("POST /admin/companies/{id}/activate", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.Activate))))
		mux.Handle("GET /admin/companies/{companyId}/employees", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.ListEmployees))))
		mux.Handle("POST /admin/companies/{companyId}/employees", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.AssociateEmployee))))
		mux.Handle("POST /admin/companies/{companyId}/employees/{employeeUserId}/deactivate", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.DeactivateEmployee))))
		mux.Handle("POST /admin/companies/{companyId}/employees/{employeeUserId}/activate", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(applicationHandlers[0].Companies.ActivateEmployee))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Settings != nil {
		handler := applicationHandlers[0].Settings
		mux.Handle("GET /admin/settings/seller", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Get))))
		mux.Handle("PUT /admin/settings/seller", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Update))))
		mux.Handle("GET /admin/settings/seller/logo", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.GetLogo))))
		mux.Handle("PUT /admin/settings/seller/logo", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.ReplaceLogo))))
		mux.Handle("DELETE /admin/settings/seller/logo", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.RemoveLogo))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].Schedule != nil {
		handler := applicationHandlers[0].Schedule
		mux.Handle("GET /admin/settings/company-shop-schedule", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Get))))
		mux.Handle("PUT /admin/settings/company-shop-schedule", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Update))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].DeliveryDays != nil {
		handler := applicationHandlers[0].DeliveryDays
		mux.Handle("GET /admin/settings/delivery-days", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Get))))
		mux.Handle("PUT /admin/settings/delivery-days", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Update))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].DeliveryExceptions != nil {
		handler := applicationHandlers[0].DeliveryExceptions
		mux.Handle("GET /admin/settings/delivery-exceptions", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.List))))
		mux.Handle("POST /admin/settings/delivery-exceptions", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Create))))
		mux.Handle("PUT /admin/settings/delivery-exceptions/{id}", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Update))))
		mux.Handle("DELETE /admin/settings/delivery-exceptions/{id}", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Delete))))
	}
	if len(applicationHandlers) > 0 && applicationHandlers[0].ShopExceptions != nil {
		handler := applicationHandlers[0].ShopExceptions
		mux.Handle("GET /admin/settings/company-shop-date-exceptions", requireAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.List))))
		mux.Handle("POST /admin/settings/company-shop-date-exceptions", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Create))))
		mux.Handle("PUT /admin/settings/company-shop-date-exceptions/{id}", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Update))))
		mux.Handle("DELETE /admin/settings/company-shop-date-exceptions/{id}", requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(handler.Delete))))
	}

	// Le Catalogue V1 est une lecture authentifiée réservée aux comptes clients
	// USER. Aucun GET n'exige de preuve CSRF.
	catalogAccess := auth.RequireShopCustomer
	if len(applicationHandlers) > 0 && applicationHandlers[0].Shop != nil {
		catalogAccess = applicationHandlers[0].Shop.RequireCatalogAccess
	}
	mux.Handle("GET /catalog/categories",
		requireAuthentication(catalogAccess(http.HandlerFunc(catalogHandler.ListCategories))))
	mux.Handle("GET /catalog/products",
		requireAuthentication(catalogAccess(http.HandlerFunc(catalogHandler.ListProducts))))
	mux.Handle("GET /catalog/products/{id}/image",
		requireAuthentication(catalogAccess(http.HandlerFunc(catalogHandler.GetProductImage))))
	mux.Handle("GET /catalog/products/{id}/image/320",
		requireAuthentication(catalogAccess(http.HandlerFunc(catalogHandler.GetProductThumbnail))))
	mux.Handle("POST /catalog/cart/validate",
		requireMutationAuthentication(catalogAccess(http.HandlerFunc(catalogHandler.ValidateCart))))

	// Le Router reçoit le handler métier déjà assemblé : il ne connaît ni pool,
	// ni repository, ni service. GET valide la session sans exiger de preuve CSRF.
	mux.Handle("GET /admin/categories",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.List))))

	// Les mutations valident session puis CSRF avant l'autorisation ADMIN.
	// RequireAdmin peut ainsi se limiter à l'Identity déposée dans le contexte.
	mux.Handle("POST /admin/categories",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.Create))))
	mux.Handle("PUT /admin/categories/order",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(categoryHandler.Reorder))))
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
	mux.Handle("PUT /admin/subcategories/order",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.Reorder))))
	mux.Handle("PUT /admin/subcategories/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.Update))))
	mux.Handle("DELETE /admin/subcategories/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(subcategoryHandler.Delete))))

	// Les lectures Products authentifient puis autorisent ADMIN sans CSRF. Les
	// mutations réutilisent le middleware qui valide session et CSRF, actualise
	// l'activité, place l'identité dans le contexte, puis laisse RequireAdmin
	// contrôler le rôle avant le Handler.
	mux.Handle("GET /admin/products",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ListAdmin))))
	mux.Handle("GET /admin/products/export",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ExportAdmin))))
	mux.Handle("POST /admin/products/import/validate",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ValidateImport))))
	mux.Handle("PUT /admin/products/import",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.Import))))
	mux.Handle("GET /admin/products/unpublished",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ListUnpublishedAdmin))))
	mux.Handle("GET /admin/product-taxonomy",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ListAdminTaxonomy))))
	mux.Handle("GET /admin/tax-categories",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ListAdminTaxCategories))))
	mux.Handle("POST /admin/products",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.CreateAdmin))))
	mux.Handle("POST /admin/products/{id}/publications",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.PublishExistingAdmin))))
	mux.Handle("GET /admin/products/{id}",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.GetByID))))
	mux.Handle("PUT /admin/products/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.Update))))
	mux.Handle("PATCH /admin/products/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.UpdateAdmin))))
	mux.Handle("POST /admin/products/{id}/activate",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.ActivateAdmin))))
	mux.Handle("POST /admin/products/{id}/deactivate",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(productHandler.DeactivateAdmin))))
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
	// La gestion globale conserve les promotions désactivées dans l'historique.
	mux.Handle("GET /admin/promotions",
		requireAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.ListAdmin))))
	mux.Handle("POST /admin/promotions",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.CreateAdmin))))
	mux.Handle("PATCH /admin/promotions/{id}",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.UpdateAdmin))))
	mux.Handle("POST /admin/promotions/{id}/disable",
		requireMutationAuthentication(auth.RequireAdmin(http.HandlerFunc(promotionHandler.DisableAdmin))))

	// return transmet le routeur à l’appelant, qui le donne au serveur HTTP.
	return mux
}
