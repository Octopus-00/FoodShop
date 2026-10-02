// main assemble les dépendances : configuration, connexion migrations, Runner,
// pool HTTP, repositories, services et handlers. Aucun métier n'est défini ici.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"foodshop/api/internal/auth"
	"foodshop/api/internal/catalog"
	"foodshop/api/internal/categories"
	"foodshop/api/internal/claims"
	"foodshop/api/internal/clientip"
	"foodshop/api/internal/companies"
	"foodshop/api/internal/config"
	"foodshop/api/internal/contact"
	"foodshop/api/internal/contactcaptcha"
	"foodshop/api/internal/dashboard"
	"foodshop/api/internal/database"
	"foodshop/api/internal/deliverydays"
	"foodshop/api/internal/deliveryexceptions"
	"foodshop/api/internal/filedeletion"
	apihttp "foodshop/api/internal/http"
	"foodshop/api/internal/invoices"
	"foodshop/api/internal/mailer"
	"foodshop/api/internal/migrations"
	"foodshop/api/internal/observability"
	"foodshop/api/internal/orders"
	"foodshop/api/internal/packaging"
	"foodshop/api/internal/passwordtokens"
	"foodshop/api/internal/products"
	"foodshop/api/internal/profile"
	"foodshop/api/internal/promotions"
	"foodshop/api/internal/schedule"
	"foodshop/api/internal/sessions"
	"foodshop/api/internal/settings"
	"foodshop/api/internal/shopexceptions"
	"foodshop/api/internal/stock"
	"foodshop/api/internal/storage"
	"foodshop/api/internal/subcategories"
	"foodshop/api/internal/users"
)

func main() {
	// run retourne après ses defer : Fatal n'empêche donc pas la fermeture du pool.
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func loadRuntimeEnvironment() error { return config.LoadDotEnvOptional() }

const (
	httpReadHeaderTimeout = 5 * time.Second
	httpReadTimeout       = 2 * time.Minute
	httpWriteTimeout      = 3 * time.Minute
	httpIdleTimeout       = 60 * time.Second
	httpMaxHeaderBytes    = 32 * 1024
)

func newHTTPServer(address string, handler http.Handler) *http.Server {
	// Ces limites appartiennent à l'enveloppe réseau du processus. Elles bornent
	// en un seul endroit les en-têtes, la lecture complète, l'écriture et le
	// maintien des connexions, indépendamment des handlers métier.
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: httpReadHeaderTimeout,
		ReadTimeout:       httpReadTimeout,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       httpIdleTimeout,
		MaxHeaderBytes:    httpMaxHeaderBytes,
	}
}

func run() error {
	// En développement comme en production, le processus commence par charger
	// son environnement puis valide ses paramètres initiaux avant d'ouvrir une
	// connexion ou un port. Load n'invente aucune valeur sensible manquante.
	if err := loadRuntimeEnvironment(); err != nil {
		return fmt.Errorf("chargement .env : %w", err)
	}
	cfg := config.Load()
	httpAddress, err := config.LoadHTTPAddress()
	if err != nil {
		return err
	}
	trustedProxies, err := config.LoadTrustedProxyCIDRs()
	if err != nil {
		return err
	}
	clientIPResolver := clientip.NewResolver(trustedProxies)
	secure, err := config.LoadCookieSecure()
	if err != nil {
		return err
	}
	mailerConfig, err := config.LoadMailer()
	if err != nil {
		return fmt.Errorf("configuration mailer : %w", err)
	}
	passwordMailer, err := mailer.NewSMTP(mailerConfig)
	if err != nil {
		return fmt.Errorf("initialisation mailer : %w", err)
	}
	contactService := contact.NewService(passwordMailer)
	captchaManager, err := contactcaptcha.NewManager()
	if err != nil {
		return errors.New("initialisation CAPTCHA impossible")
	}
	captchaRenderer := contactcaptcha.NewRenderer()
	contactHandler := contact.NewHandler(contactService, clientIPResolver).WithCaptcha(
		captchaManager,
		captchaRenderer,
		contact.NewCaptchaGenerationLimiter(),
	)
	// Ce contexte devient la racine du cycle de vie : Ctrl-C et SIGTERM
	// déclenchent le même chemin d'arrêt pour le serveur et le worker.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Les migrations utilisent une connexion séquentielle dédiée. Le schéma est
	// mis à niveau avant la création du pool et avant toute acceptation HTTP : une
	// version incompatible empêche donc le serveur de devenir disponible.
	conn, err := database.Connect(cfg)
	if err != nil {
		return errors.New("connexion PostgreSQL migrations impossible")
	}
	defer conn.Close(context.Background())
	log.Println("Connexion PostgreSQL migrations : OK")
	runner := migrations.NewRunner(conn, "migrations")
	if err := runner.Run(); err != nil {
		return fmt.Errorf("migrations : %w", err)
	}
	log.Println("Migration Runner : OK")

	// Le pool concurrent est ouvert seulement après les migrations. Ping est borné
	// par ce contexte ; defer Close attend le retour de run, après l'arrêt HTTP.
	poolCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	pool, err := database.ConnectPool(poolCtx, cfg)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()
	log.Println("Pool PostgreSQL HTTP : OK")
	// À partir d'ici, run joue le rôle de composition root. Il construit les
	// adaptateurs concrets puis injecte explicitement repositories, services et
	// handlers ; les packages métier ne recherchent pas eux-mêmes leurs dépendances.
	httpMetrics := observability.NewHTTPMetrics()
	observabilityHandler := observability.NewHandler(pool, httpMetrics)
	userRepository := users.NewRepository(pool)
	passwordTokenService := passwordtokens.NewService(passwordtokens.NewPostgreSQLStore(pool), auth.HashPassword)
	passwordDeliveryService := passwordtokens.NewDeliveryService(passwordTokenService, userRepository, passwordMailer, mailerConfig.PublicURL)
	passwordHandler := passwordtokens.NewHandler(passwordTokenService, passwordDeliveryService, func(ctx context.Context) (passwordtokens.Actor, bool) {
		identity, ok := auth.IdentityFromContext(ctx)
		return passwordtokens.Actor{UserID: identity.UserID, Role: identity.Role}, ok
	}, clientIPResolver)
	adminUserCreateService := users.NewAdminCreateService(userRepository, auth.HashPassword).WithInvitation(passwordtokens.GenerateSecret, passwordMailer, mailerConfig.PublicURL, passwordTokenService.RevokeIssued)
	adminUserDetailService := users.NewAdminDetailService(userRepository)
	adminUserActivationService := users.NewAdminActivationService(users.NewPostgreSQLAdminActivationRepository(pool))
	adminUsersHandler := users.NewAdminHandler(userRepository).WithCreate(adminUserCreateService,
		func(ctx context.Context) (users.AdminCreateActor, bool) {
			identity, ok := auth.IdentityFromContext(ctx)
			return users.AdminCreateActor{UserID: identity.UserID, Role: identity.Role}, ok
		}).WithDetailUpdate(adminUserDetailService,
		func(ctx context.Context) (users.AdminCreateActor, bool) {
			identity, ok := auth.IdentityFromContext(ctx)
			return users.AdminCreateActor{UserID: identity.UserID, Role: identity.Role}, ok
		}).WithActivation(adminUserActivationService)
	profileRepository := profile.NewRepository(pool)
	profileService := profile.NewService(profileRepository)
	profileHandler := profile.NewHandler(profileService)
	companyRepository := companies.NewRepository(pool)
	companyCreateService := companies.NewCreateService(companyRepository, auth.HashPassword).WithInvitation(passwordtokens.GenerateSecret, passwordMailer, mailerConfig.PublicURL, passwordTokenService.RevokeIssued)
	companyDetailService := companies.NewDetailService(companyRepository)
	companyActivationService := companies.NewActivationService(companyRepository)
	companyEmployeeService := companies.NewEmployeeAssociationService(companyRepository)
	companyHandler := companies.NewHandler(companyRepository).WithCreate(companyCreateService,
		func(ctx context.Context) (companies.AdminActor, bool) {
			identity, ok := auth.IdentityFromContext(ctx)
			return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
		}).WithDetailUpdate(companyDetailService,
		func(ctx context.Context) (companies.AdminActor, bool) {
			identity, ok := auth.IdentityFromContext(ctx)
			return companies.AdminActor{UserID: identity.UserID, Role: identity.Role}, ok
		}).WithActivation(companyActivationService).WithEmployees(companyEmployeeService)
	employeeCompaniesService := companies.NewEmployeeCompaniesService(companyRepository)
	employeeCompaniesHandler := companies.NewEmployeeCompaniesHandler(employeeCompaniesService,
		func(ctx context.Context) (companies.EmployeeShopIdentity, bool) {
			identity, ok := auth.IdentityFromContext(ctx)
			return companies.EmployeeShopIdentity{UserID: identity.UserID, Role: identity.Role, CustomerType: identity.CustomerType}, ok
		})
	authService, err := auth.NewService(userRepository, auth.VerifyPassword)
	if err != nil {
		return fmt.Errorf("initialisation auth : %w", err)
	}
	sessionRepository := sessions.NewRepository(pool)
	sessionService := sessions.NewService(sessionRepository, nil, nil)
	cookieConfig := auth.CookieConfig{LocalHTTP: !secure}
	authHandler := auth.NewHandler(authService, sessionService, cookieConfig, clientIPResolver)
	// Le même pool concurrent alimente la chaîne catégories. Chaque couche reçoit
	// uniquement sa dépendance : persistance, règles métier, puis protocole HTTP.
	categoryRepository := categories.NewRepository(pool)
	categoryService := categories.NewService(categoryRepository)
	categoryHandler := categories.NewHandler(categoryService)
	// Les sous-catégories réutilisent le pool HTTP concurrent déjà ouvert.
	subcategoryRepository := subcategories.NewRepository(pool)
	subcategoryService := subcategories.NewService(subcategoryRepository)
	subcategoryHandler := subcategories.NewHandler(subcategoryService)
	// Products partage le pool et réutilise les repositories de lecture Category
	// et Subcategory : aucun accès PostgreSQL supplémentaire n'est ouvert.
	productRepository := products.NewRepository(pool)
	// STORAGE_ROOT est obligatoire dès que les mutations image sont exposées.
	// PostgreSQL conserve des clés portables ; ce store traduit ces clés en
	// fichiers sous la racine runtime, qui demeure extérieure à la base.
	// Le constructeur refuse une racine absente ou invalide, sans fallback local.
	imageStore, err := storage.NewLocalImageStore(cfg.StorageRoot)
	if err != nil {
		return fmt.Errorf("initialisation stockage images : %w", err)
	}
	productService := products.NewProductService(productRepository, categoryRepository, subcategoryRepository, imageStore)
	productHandler := products.NewHandler(productService)
	sellerRepository := settings.NewRepository(pool)
	sellerService := settings.NewService(sellerRepository, imageStore)
	sellerHandler := settings.NewHandler(sellerService)
	scheduleRepository := schedule.NewRepository(pool)
	scheduleService := schedule.NewService(scheduleRepository)
	scheduleHandler := schedule.NewHandler(scheduleService)
	deliveryDaysRepository := deliverydays.NewRepository(pool)
	deliveryDaysService := deliverydays.NewService(deliveryDaysRepository)
	deliveryDaysHandler := deliverydays.NewHandler(deliveryDaysService)
	deliveryExceptionRepository := deliveryexceptions.NewRepository(pool)
	deliveryExceptionService := deliveryexceptions.NewService(deliveryExceptionRepository)
	deliveryExceptionHandler := deliveryexceptions.NewHandler(deliveryExceptionService)
	shopExceptionRepository := shopexceptions.NewRepository(pool)
	shopExceptionService := shopexceptions.NewService(shopExceptionRepository)
	shopExceptionHandler := shopexceptions.NewHandler(shopExceptionService)
	// Catalogue réutilise le pool et le stockage existants. Son Repository ne
	// partage aucun DTO ni aucune route avec l'administration Products.
	catalogRepository := catalog.NewRepository(pool)
	catalogService := catalog.NewService(catalogRepository, nil)
	catalogImageService := catalog.NewImageService(catalogService, imageStore, log.Default())
	catalogHandler := catalog.NewHandler(catalogService, catalogImageService)
	// Promotions partage le pool HTTP et réutilise le Product Repository déjà
	// construit comme lecteur : aucun second pool ni accès Product dupliqué.
	promotionRepository := promotions.NewRepository(pool)
	promotionService := promotions.NewService(promotionRepository, productRepository)
	promotionAdminService := promotions.NewAdminService(promotionRepository, productRepository)
	promotionHandler := promotions.NewHandler(promotionService).WithAdminService(promotionAdminService)
	// Checkout partage le pool HTTP. Le Transactor ouvre une transaction par
	// appel, tandis que le générateur et le Service sont construits une seule fois.
	orderTransactor := orders.NewTransactor(pool)
	orderNumberGenerator, err := orders.NewOrderNumberGenerator()
	if err != nil {
		return fmt.Errorf("initialisation générateur de commandes : %w", err)
	}
	checkoutService := orders.NewCheckoutService(orderTransactor, orderNumberGenerator)
	shopAccessService := orders.NewCompanyShopAccessService(pool, nil)
	shopStatusHandler := orders.NewShopStatusHandler(shopAccessService)
	clientOrderRepository := orders.NewClientOrderRepository(pool)
	clientOrderService := orders.NewClientOrderService(clientOrderRepository)
	adminOrderRepository := orders.NewAdminOrderRepository(pool)
	invoiceIssuer := invoices.NewIssuer(invoices.NewNumberGenerator(), imageStore)
	invoiceReader := invoices.NewReader(pool)
	// Les PDF utilisent la même racine runtime mais un store spécialisé. Comme
	// pour les images, la base conserve la clé du document et non ses octets.
	documentStore, err := storage.NewLocalDocumentStore(cfg.StorageRoot)
	if err != nil {
		return fmt.Errorf("initialisation stockage documents : %w", err)
	}
	invoicePDFRepository := invoices.NewPDFRepository(pool)
	invoicePDFRenderer := invoices.NewPDFRenderer(imageStore)
	invoicePDFService := invoices.NewPDFService(invoiceReader, invoicePDFRepository, invoicePDFRenderer, documentStore)
	invoiceHandler := invoices.NewHandler(invoiceReader, imageStore).WithPDFService(invoicePDFService)
	clientInvoiceHandler := invoices.NewClientHandler(invoices.NewClientReader(pool), imageStore).WithPDFService(invoicePDFService)
	adminOrderValidationService := orders.NewAdminOrderValidationService(orderTransactor, invoiceIssuer)
	adminOrderEditService := orders.NewAdminOrderEditService(orderTransactor)
	adminOrderPaymentService := orders.NewAdminOrderPaymentService(orderTransactor)
	adminOrderPreparationService := orders.NewAdminOrderPreparationService(orderTransactor)
	adminOrderDeliveryService := orders.NewAdminOrderDeliveryService(orderTransactor)
	adminOrderDeliveredService := orders.NewAdminOrderDeliveredService(orderTransactor)
	packagingRepository := packaging.NewRepository(pool)
	packagingHandler := packaging.NewHandler(packagingRepository).WithLedger(packaging.NewService(packagingRepository))
	claimRepository := claims.NewRepository(pool)
	claimService := claims.NewService(claimRepository, claimRepository)
	claimHandler := claims.NewHandler(claimService)
	adminOrderCancellationService := orders.NewAdminOrderCancellationService(orderTransactor)
	orderHandler := orders.NewAdminHandler(checkoutService, adminOrderRepository, adminOrderValidationService).
		WithClientOrders(clientOrderService).
		WithAdminOrderEditor(adminOrderEditService).
		WithAdminOrderPayment(adminOrderPaymentService).
		WithAdminOrderPreparation(adminOrderPreparationService).
		WithAdminOrderDelivery(adminOrderDeliveryService).
		WithAdminOrderDelivered(adminOrderDeliveredService).
		WithAdminOrderCancellation(adminOrderCancellationService)
	dashboardRepository := dashboard.NewRepository(pool)
	dashboardService := dashboard.NewService(dashboardRepository)
	dashboardHandler := dashboard.NewHandler(dashboardService)
	stockRepository := stock.NewRepository(pool)
	stockService := stock.NewService(stockRepository)
	stockHandler := stock.NewHandler(stockRepository, stockService).WithMovementReader(stockRepository)
	// Le worker partage le pool et le stockage du serveur. Son contexte est annulé
	// avant la fermeture du pool ; sa goroutine est toujours attendue par le defer.
	deletionRepository := filedeletion.NewRepository(pool)
	deletionWorker := filedeletion.NewWorker(deletionRepository, imageStore, log.Default())
	// Login et la validation partagent la même instance de service sessions et
	// la même configuration : le cookie émis est celui recherché par le middleware.
	requireAuthentication := auth.RequireAuthentication(sessionService, cookieConfig)
	requireMutationAuthentication := auth.RequireMutationAuthentication(sessionService, cookieConfig)
	// Le routeur est la dernière frontière de composition : il associe les
	// handlers déjà construits aux routes et middlewares, sans recréer leurs
	// dépendances ni exécuter de logique métier au démarrage.
	router := apihttp.NewRouter(authHandler, catalogHandler, categoryHandler, subcategoryHandler, productHandler, promotionHandler, orderHandler, requireAuthentication, requireMutationAuthentication, apihttp.ApplicationHandlers{Contact: contactHandler, Dashboard: dashboardHandler, Stock: stockHandler, Users: adminUsersHandler, Companies: companyHandler, EmployeeCompanies: employeeCompaniesHandler, Settings: sellerHandler, Schedule: scheduleHandler, DeliveryDays: deliveryDaysHandler, DeliveryExceptions: deliveryExceptionHandler, ShopExceptions: shopExceptionHandler, Invoices: invoiceHandler, ClientInvoices: clientInvoiceHandler, Profile: profileHandler, Shop: shopStatusHandler, Packaging: packagingHandler, Passwords: passwordHandler, Claims: claimHandler, Infrastructure: observabilityHandler})
	if secure {
		log.Println("Cookie : __Host-foodshop_session, Secure=true")
	} else {
		log.Println("Cookie local explicite : foodshop_session, Secure=false")
	}
	// Le middleware métrique enveloppe le routeur complet : il observe aussi les
	// refus produits par les middlewares d'authentification et de validation.
	server := newHTTPServer(httpAddress, httpMetrics.Middleware(router))
	// Listen précède le message : le port est réellement réservé à cet instant.
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("écoute HTTP : %w", err)
	}
	// Le worker partage le contexte de signaux, mais reçoit une annulation dédiée
	// afin que le defer puisse garantir sa fin avant la fermeture du pool partagé.
	workerCtx, cancelWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		deletionWorker.Run(workerCtx)
		close(workerDone)
	}()
	defer func() {
		cancelWorker()
		<-workerDone
	}()
	// Serve doit tourner en parallèle du select : le processus réagit soit à une
	// erreur réseau, soit à un signal. Le canal bufferisé laisse la goroutine
	// publier son résultat même pendant la séquence d'arrêt.
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("FoodShop API : serveur HTTP démarré sur %s", server.Addr)
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// Shutdown cesse d'accepter de nouvelles connexions et accorde dix secondes
		// aux requêtes actives. Close force la fermeture si cette borne est dépassée.
		// Au retour de run, les defer annulent puis attendent le worker, ferment le
		// pool HTTP, puis la connexion de migrations, dans cet ordre.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("arrêt HTTP : %w", err)
		}
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		log.Println("Serveur HTTP arrêté ; fermeture du pool et de la connexion migrations")
		return nil
	}
}
