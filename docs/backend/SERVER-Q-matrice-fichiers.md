# SERVER-Q — Matrice exhaustive des fichiers backend

## Périmètre et lecture

Cette matrice est générée à partir des fichiers backend pertinents suivis par Git au HEAD audité. Elle inclut le Go, les migrations actives, les commandes, scripts, configurations de déploiement, outils de performance et manifests de backfill. Les copies historiques non actives, fichiers locaux ignorés et artefacts runtime sont exclus.

| Path | Category | Domain | Complexity | Coverage | Primary Doc | Reason |
|---|---|---|---|---|---|---|
| `api/backfill/order_customer_type_073.json` | Backfill manifest | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage backfill manifest couvert par SERVER-O. |
| `api/backfill/order_customer_type_073.json.sha256` | Backfill manifest | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage backfill manifest couvert par SERVER-O. |
| `api/cmd/dev-seed-catalog-volume/main.go` | Go production | Communication/Ops | COMPLEX | COMPLETE | SERVER-O | Mécanisme main du domaine Communication/Ops, expliqué par SERVER-O. |
| `api/cmd/dev-seed-catalog-volume/main_test.go` | Go test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Tests de main couverts par SERVER-O et SERVER-P. |
| `api/cmd/dev-seed-catalog/main.go` | Go production | Communication/Ops | COMPLEX | COMPLETE | SERVER-O | Mécanisme main du domaine Communication/Ops, expliqué par SERVER-O. |
| `api/cmd/dev-seed-catalog/main_integration_test.go` | Go test | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Tests de main_integration couverts par SERVER-O et SERVER-P. |
| `api/cmd/dev-seed-catalog/main_test.go` | Go test | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Tests de main couverts par SERVER-O et SERVER-P. |
| `api/cmd/dev-seed-users/main.go` | Go production | Communication/Ops | COMPLEX | COMPLETE | SERVER-O | Mécanisme main du domaine Communication/Ops, expliqué par SERVER-O. |
| `api/cmd/dev-seed-users/main_test.go` | Go test | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Tests de main couverts par SERVER-O et SERVER-P. |
| `api/cmd/migration-check/main.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Fichier mécanique main, couvert par le domaine SERVER-E. |
| `api/cmd/server/main.go` | Go production | Core/Infra | COMPLEX | COMPLETE | SERVER-B | Mécanisme main du domaine Core/Infra, expliqué par SERVER-B. |
| `api/cmd/server/main_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-B | Tests de main couverts par SERVER-B et SERVER-P. |
| `api/go.mod` | Module/config | Core/Infra | SIMPLE | SUFFICIENT | SERVER-B | Dépendance ou configuration du module couverte par SERVER-B. |
| `api/go.sum` | Module/config | Core/Infra | SIMPLE | SUFFICIENT | SERVER-B | Dépendance ou configuration du module couverte par SERVER-B. |
| `api/internal/auth/catalog_authorization_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de catalog_authorization couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/handler.go` | Go production | Auth | MODERATE | COMPLETE | SERVER-D | Mécanisme handler du domaine Auth, expliqué par SERVER-D. |
| `api/internal/auth/handler_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de handler couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/login_integration_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de login_integration couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/login_ratelimit_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de login_ratelimit couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/logout.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique logout, couvert par le domaine SERVER-D. |
| `api/internal/auth/logout_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de logout couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/me.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique me, couvert par le domaine SERVER-D. |
| `api/internal/auth/me_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de me couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/middleware.go` | Go production | Auth | MODERATE | COMPLETE | SERVER-D | Mécanisme middleware du domaine Auth, expliqué par SERVER-D. |
| `api/internal/auth/middleware_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de middleware couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/password.go` | Go production | Auth | MODERATE | COMPLETE | SERVER-D | Mécanisme password du domaine Auth, expliqué par SERVER-D. |
| `api/internal/auth/password_policy_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de password_policy couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/password_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de password couverts par SERVER-D et SERVER-P. |
| `api/internal/auth/passwordpolicy/password.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique password, couvert par le domaine SERVER-D. |
| `api/internal/auth/service.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique service, couvert par le domaine SERVER-D. |
| `api/internal/auth/service_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de service couverts par SERVER-D et SERVER-P. |
| `api/internal/catalog/cart_validation.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique cart_validation, couvert par le domaine SERVER-G. |
| `api/internal/catalog/cart_validation_http.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme cart_validation_http du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/catalog/cart_validation_http_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de cart_validation_http couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/cart_validation_repository.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique cart_validation_repository, couvert par le domaine SERVER-G. |
| `api/internal/catalog/cart_validation_repository_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de cart_validation_repository couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/cart_validation_sql_injection_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de cart_validation_sql_injection couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/cart_validation_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de cart_validation couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/http_handler.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme http_handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/catalog/http_handler_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de http_handler couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/image_service.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique image_service, couvert par le domaine SERVER-G. |
| `api/internal/catalog/image_service_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de image_service couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/model.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique model, couvert par le domaine SERVER-G. |
| `api/internal/catalog/repository.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme repository du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/catalog/repository_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de repository_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/repository_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de repository couverts par SERVER-G et SERVER-P. |
| `api/internal/catalog/service.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme service du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/catalog/service_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de service couverts par SERVER-G et SERVER-P. |
| `api/internal/catalogaudience/audience.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique audience, couvert par le domaine SERVER-G. |
| `api/internal/catalogaudience/audience_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de audience couverts par SERVER-G et SERVER-P. |
| `api/internal/categories/handler.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/categories/handler_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de handler couverts par SERVER-G et SERVER-P. |
| `api/internal/categories/model.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique model, couvert par le domaine SERVER-G. |
| `api/internal/categories/repository.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme repository du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/categories/repository_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de repository_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/categories/repository_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de repository couverts par SERVER-G et SERVER-P. |
| `api/internal/categories/service.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique service, couvert par le domaine SERVER-G. |
| `api/internal/categories/service_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de service couverts par SERVER-G et SERVER-P. |
| `api/internal/claims/admin_http.go` | Go production | Claims | COMPLEX | COMPLETE | SERVER-M | Mécanisme admin_http du domaine Claims, expliqué par SERVER-M. |
| `api/internal/claims/admin_http_test.go` | Go test | Claims | COMPLEX | COMPLETE | SERVER-P + SERVER-M | Tests de admin_http couverts par SERVER-M et SERVER-P. |
| `api/internal/claims/credit_owner_serialization_integration_test.go` | Go test | Claims | COMPLEX | COMPLETE | SERVER-P + SERVER-M | Tests de credit_owner_serialization_integration couverts par SERVER-M et SERVER-P. |
| `api/internal/claims/errors.go` | Go production | Claims | SIMPLE | SUFFICIENT | SERVER-M | Fichier mécanique errors, couvert par le domaine SERVER-M. |
| `api/internal/claims/model.go` | Go production | Claims | MODERATE | COMPLETE | SERVER-M | Mécanisme model du domaine Claims, expliqué par SERVER-M. |
| `api/internal/claims/repository.go` | Go production | Claims | COMPLEX | COMPLETE | SERVER-M | Mécanisme repository du domaine Claims, expliqué par SERVER-M. |
| `api/internal/claims/repository_integration_test.go` | Go test | Claims | COMPLEX | COMPLETE | SERVER-P + SERVER-M | Tests de repository_integration couverts par SERVER-M et SERVER-P. |
| `api/internal/claims/service.go` | Go production | Claims | COMPLEX | COMPLETE | SERVER-M | Mécanisme service du domaine Claims, expliqué par SERVER-M. |
| `api/internal/claims/service_test.go` | Go test | Claims | COMPLEX | COMPLETE | SERVER-P + SERVER-M | Tests de service couverts par SERVER-M et SERVER-P. |
| `api/internal/clientip/resolver.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique resolver, couvert par le domaine SERVER-D. |
| `api/internal/clientip/resolver_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de resolver couverts par SERVER-D et SERVER-P. |
| `api/internal/companies/admin_activation.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_activation, couvert par le domaine SERVER-F. |
| `api/internal/companies/admin_activation_handler.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_activation_handler, couvert par le domaine SERVER-F. |
| `api/internal/companies/admin_activation_handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_activation_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_activation_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_activation_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_activation_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_activation_repository, couvert par le domaine SERVER-F. |
| `api/internal/companies/admin_activation_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_activation couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_create.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_create du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/admin_create_handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_create_handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/admin_create_handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_create_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_create_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_create_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_create_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_create_repository, couvert par le domaine SERVER-F. |
| `api/internal/companies/admin_create_repository_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_create_repository couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_create_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_create couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_detail.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_detail du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/admin_detail_handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_detail_handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/admin_detail_handler_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_detail_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_detail_integration_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_detail_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_detail_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_detail_repository, couvert par le domaine SERVER-F. |
| `api/internal/companies/admin_detail_repository_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_detail_repository couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_detail_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_detail couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_employee_lifecycle_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_employee_lifecycle_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_employees.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_employees, couvert par le domaine SERVER-F. |
| `api/internal/companies/admin_employees_handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_employees_handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/admin_employees_handler_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_employees_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_employees_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_employees_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/admin_employees_repository.go` | Go production | Users/Companies | COMPLEX | COMPLETE | SERVER-F | Mécanisme admin_employees_repository du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/admin_employees_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_employees couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/employee_companies.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique employee_companies, couvert par le domaine SERVER-F. |
| `api/internal/companies/employee_companies_handler.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique employee_companies_handler, couvert par le domaine SERVER-F. |
| `api/internal/companies/employee_companies_handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de employee_companies_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/employee_companies_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique employee_companies_repository, couvert par le domaine SERVER-F. |
| `api/internal/companies/employee_companies_repository_integration_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de employee_companies_repository_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/employee_companies_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de employee_companies couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/companies/handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de handler couverts par SERVER-F et SERVER-P. |
| `api/internal/companies/model.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique model, couvert par le domaine SERVER-F. |
| `api/internal/companies/repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique repository, couvert par le domaine SERVER-F. |
| `api/internal/companies/repository_sql_injection_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de repository_sql_injection couverts par SERVER-F et SERVER-P. |
| `api/internal/config/config.go` | Go production | Core/Infra | MODERATE | COMPLETE | SERVER-B | Mécanisme config du domaine Core/Infra, expliqué par SERVER-B. |
| `api/internal/config/cookie_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-B | Tests de cookie couverts par SERVER-B et SERVER-P. |
| `api/internal/config/http_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-B | Tests de http couverts par SERVER-B et SERVER-P. |
| `api/internal/config/mailer_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-B | Tests de mailer couverts par SERVER-B et SERVER-P. |
| `api/internal/config/storage_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-B | Tests de storage couverts par SERVER-B et SERVER-P. |
| `api/internal/contact/handler.go` | Go production | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Mécanisme handler du domaine Communication/Ops, expliqué par SERVER-O. |
| `api/internal/contact/handler_test.go` | Go test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Tests de handler couverts par SERVER-O et SERVER-P. |
| `api/internal/contact/model.go` | Go production | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Fichier mécanique model, couvert par le domaine SERVER-O. |
| `api/internal/contact/model_test.go` | Go test | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Tests de model couverts par SERVER-O et SERVER-P. |
| `api/internal/contact/service.go` | Go production | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Fichier mécanique service, couvert par le domaine SERVER-O. |
| `api/internal/contact/service_test.go` | Go test | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Tests de service couverts par SERVER-O et SERVER-P. |
| `api/internal/dashboard/handler.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-C | Fichier mécanique handler, couvert par le domaine SERVER-C. |
| `api/internal/dashboard/handler_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de handler couverts par SERVER-C et SERVER-P. |
| `api/internal/dashboard/model.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-C | Fichier mécanique model, couvert par le domaine SERVER-C. |
| `api/internal/dashboard/repository.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-C | Fichier mécanique repository, couvert par le domaine SERVER-C. |
| `api/internal/dashboard/repository_integration_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de repository_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/dashboard/service.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-C | Fichier mécanique service, couvert par le domaine SERVER-C. |
| `api/internal/dashboard/service_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de service couverts par SERVER-C et SERVER-P. |
| `api/internal/database/pool.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-B | Fichier mécanique pool, couvert par le domaine SERVER-B. |
| `api/internal/database/pool_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-B | Tests de pool couverts par SERVER-B et SERVER-P. |
| `api/internal/database/postgres.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-B | Fichier mécanique postgres, couvert par le domaine SERVER-B. |
| `api/internal/deliverydays/handler.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme handler du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/deliverydays/handler_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de handler couverts par SERVER-N et SERVER-P. |
| `api/internal/deliverydays/model.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique model, couvert par le domaine SERVER-N. |
| `api/internal/deliverydays/repository.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme repository du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/deliverydays/repository_integration_test.go` | Go test | Settings/Delivery | COMPLEX | COMPLETE | SERVER-P + SERVER-N | Tests de repository_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/deliverydays/repository_sql_injection_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de repository_sql_injection couverts par SERVER-N et SERVER-P. |
| `api/internal/deliverydays/service.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique service, couvert par le domaine SERVER-N. |
| `api/internal/deliverydays/service_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de service couverts par SERVER-N et SERVER-P. |
| `api/internal/deliveryexceptions/handler.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme handler du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/deliveryexceptions/handler_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de handler couverts par SERVER-N et SERVER-P. |
| `api/internal/deliveryexceptions/model.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique model, couvert par le domaine SERVER-N. |
| `api/internal/deliveryexceptions/repository.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique repository, couvert par le domaine SERVER-N. |
| `api/internal/deliveryexceptions/repository_integration_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de repository_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/deliveryexceptions/service.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique service, couvert par le domaine SERVER-N. |
| `api/internal/deliveryexceptions/service_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de service couverts par SERVER-N et SERVER-P. |
| `api/internal/filedeletion/repository.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme repository du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/filedeletion/repository_integration_test.go` | Go test | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-P + SERVER-H | Tests de repository_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/filedeletion/worker.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme worker du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/filedeletion/worker_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de worker couverts par SERVER-H et SERVER-P. |
| `api/internal/http/admin_claims_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-C | Tests de admin_claims_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_cancellation_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de admin_order_cancellation_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_cancellation_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_cancellation_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_delivered_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de admin_order_delivered_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_delivered_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_delivered_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_delivery_integration_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_delivery_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_delivery_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_delivery_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_edit_integration_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_edit_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_payment_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_payment_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_order_preparation_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de admin_order_preparation_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/admin_users_create_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de admin_users_create_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/catalog_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-C | Tests de catalog_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/catalog_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de catalog_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/claims_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de claims_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/client_invoice_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de client_invoice_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/client_orders_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de client_orders_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/companies_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de companies_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/contact_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de contact_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/dashboard_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de dashboard_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/delivery_days_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de delivery_days_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/delivery_exceptions_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de delivery_exceptions_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/employee_companies_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de employee_companies_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/health.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-C | Fichier mécanique health, couvert par le domaine SERVER-C. |
| `api/internal/http/invoice_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de invoice_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/observability_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de observability_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/orders_checkout_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-C | Tests de orders_checkout_integration couverts par SERVER-C et SERVER-P. |
| `api/internal/http/orders_router_adversarial_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de orders_router_adversarial couverts par SERVER-C et SERVER-P. |
| `api/internal/http/orders_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de orders_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/packaging_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de packaging_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/products_router_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-C | Tests de products_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/profile_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de profile_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/promotions_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de promotions_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/router.go` | Go production | Core/Infra | COMPLEX | COMPLETE | SERVER-C | Mécanisme router du domaine Core/Infra, expliqué par SERVER-C. |
| `api/internal/http/router_shopexceptions_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de router_shopexceptions couverts par SERVER-C et SERVER-P. |
| `api/internal/http/router_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-C | Tests de router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/schedule_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de schedule_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/settings_router_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-C | Tests de settings_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/shop_catalog_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de shop_catalog_router couverts par SERVER-C et SERVER-P. |
| `api/internal/http/users_router_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-C | Tests de users_router couverts par SERVER-C et SERVER-P. |
| `api/internal/invoices/allocation.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme allocation du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/allocation_test.go` | Go test | Invoices | SIMPLE | SUFFICIENT | SERVER-P + SERVER-L | Tests de allocation couverts par SERVER-L et SERVER-P. |
| `api/internal/invoices/client_handler.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme client_handler du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/client_reader.go` | Go production | Invoices | SIMPLE | SUFFICIENT | SERVER-L | Fichier mécanique client_reader, couvert par le domaine SERVER-L. |
| `api/internal/invoices/client_reader_test.go` | Go test | Invoices | SIMPLE | SUFFICIENT | SERVER-P + SERVER-L | Tests de client_reader couverts par SERVER-L et SERVER-P. |
| `api/internal/invoices/errors.go` | Go production | Invoices | SIMPLE | SUFFICIENT | SERVER-L | Fichier mécanique errors, couvert par le domaine SERVER-L. |
| `api/internal/invoices/handler.go` | Go production | Invoices | COMPLEX | COMPLETE | SERVER-L | Mécanisme handler du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/handler_test.go` | Go test | Invoices | MODERATE | COMPLETE | SERVER-P + SERVER-L | Tests de handler couverts par SERVER-L et SERVER-P. |
| `api/internal/invoices/issuer.go` | Go production | Invoices | COMPLEX | COMPLETE | SERVER-L | Mécanisme issuer du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/model.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme model du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/number.go` | Go production | Invoices | SIMPLE | SUFFICIENT | SERVER-L | Fichier mécanique number, couvert par le domaine SERVER-L. |
| `api/internal/invoices/number_test.go` | Go test | Invoices | SIMPLE | SUFFICIENT | SERVER-P + SERVER-L | Tests de number couverts par SERVER-L et SERVER-P. |
| `api/internal/invoices/pdf_renderer.go` | Go production | Invoices | COMPLEX | COMPLETE | SERVER-L | Mécanisme pdf_renderer du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/pdf_renderer_test.go` | Go test | Invoices | COMPLEX | COMPLETE | SERVER-P + SERVER-L | Tests de pdf_renderer couverts par SERVER-L et SERVER-P. |
| `api/internal/invoices/pdf_repository.go` | Go production | Invoices | SIMPLE | SUFFICIENT | SERVER-L | Fichier mécanique pdf_repository, couvert par le domaine SERVER-L. |
| `api/internal/invoices/pdf_service.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme pdf_service du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/pdf_service_test.go` | Go test | Invoices | COMPLEX | COMPLETE | SERVER-P + SERVER-L | Tests de pdf_service couverts par SERVER-L et SERVER-P. |
| `api/internal/invoices/reader.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme reader du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/invoices/reader_test.go` | Go test | Invoices | MODERATE | COMPLETE | SERVER-P + SERVER-L | Tests de reader couverts par SERVER-L et SERVER-P. |
| `api/internal/mailer/mailer.go` | Go production | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Mécanisme mailer du domaine Communication/Ops, expliqué par SERVER-O. |
| `api/internal/mailer/mailer_test.go` | Go test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Tests de mailer couverts par SERVER-O et SERVER-P. |
| `api/internal/migrations/claim_replacements_materialization_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-E | Tests de claim_replacements_materialization_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/claims_foundation_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-E | Tests de claims_foundation_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/credit_note_settlement_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-E | Tests de credit_note_settlement_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/credit_notes_materialization_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-E | Tests de credit_notes_materialization_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/order_customer_type_contract_integration_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-E | Tests de order_customer_type_contract_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/order_customer_type_integration_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-E | Tests de order_customer_type_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/product_import_idempotency_integration_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-E | Tests de product_import_idempotency_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/promotion_minimum_quantity_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-E | Tests de promotion_minimum_quantity_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/quantity_v2_foundation_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-E | Tests de quantity_v2_foundation_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/runner.go` | Go production | Core/Infra | COMPLEX | COMPLETE | SERVER-E | Mécanisme runner du domaine Core/Infra, expliqué par SERVER-E. |
| `api/internal/migrations/taxonomy_display_order_integration_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-E | Tests de taxonomy_display_order_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/migrations/taxonomy_reorder_integration_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-E | Tests de taxonomy_reorder_integration couverts par SERVER-E et SERVER-P. |
| `api/internal/observability/handler.go` | Go production | Core/Infra | MODERATE | COMPLETE | SERVER-O | Mécanisme handler du domaine Core/Infra, expliqué par SERVER-O. |
| `api/internal/observability/handler_test.go` | Go test | Core/Infra | MODERATE | COMPLETE | SERVER-P + SERVER-O | Tests de handler couverts par SERVER-O et SERVER-P. |
| `api/internal/observability/http_metrics.go` | Go production | Core/Infra | COMPLEX | COMPLETE | SERVER-O | Mécanisme http_metrics du domaine Core/Infra, expliqué par SERVER-O. |
| `api/internal/observability/http_metrics_test.go` | Go test | Core/Infra | COMPLEX | COMPLETE | SERVER-P + SERVER-O | Tests de http_metrics couverts par SERVER-O et SERVER-P. |
| `api/internal/observability/pprof.go` | Go production | Core/Infra | SIMPLE | SUFFICIENT | SERVER-O | Fichier mécanique pprof, couvert par le domaine SERVER-O. |
| `api/internal/observability/pprof_test.go` | Go test | Core/Infra | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Tests de pprof couverts par SERVER-O et SERVER-P. |
| `api/internal/orders/admin_order_cancellation.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_cancellation, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_cancellation_http.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_cancellation_http, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_cancellation_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_cancellation_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_cancellation_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_cancellation_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_cancellation_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_cancellation couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_delivered.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme admin_order_delivered du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_order_delivered_http.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_delivered_http, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_delivered_http_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_delivered_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_delivered_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_delivered_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_delivered_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_delivered_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_delivered_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_delivered couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_delivery.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique admin_order_delivery, couvert par le domaine SERVER-N. |
| `api/internal/orders/admin_order_delivery_http.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique admin_order_delivery_http, couvert par le domaine SERVER-N. |
| `api/internal/orders/admin_order_delivery_http_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de admin_order_delivery_http couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/admin_order_delivery_integration_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de admin_order_delivery_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/admin_order_delivery_repository.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique admin_order_delivery_repository, couvert par le domaine SERVER-N. |
| `api/internal/orders/admin_order_delivery_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de admin_order_delivery couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/admin_order_detail_http.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme admin_order_detail_http du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_order_detail_http_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_detail_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_edit.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme admin_order_edit du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_order_edit_http.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme admin_order_edit_http du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_order_edit_http_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_edit_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_edit_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_edit_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_edit_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_edit_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_packaging_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_packaging_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_packaging_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_packaging_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_payment.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_payment, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_payment_http.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_payment_http, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_payment_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_payment_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_payment_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_payment_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_payment_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_payment_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_payment_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_payment couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_preparation.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_preparation, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_preparation_http.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_preparation_http, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_preparation_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_preparation_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_preparation_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_preparation_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_preparation_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_preparation_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_preparation_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_preparation couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_repricing.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-I | Fichier mécanique admin_order_repricing, couvert par le domaine SERVER-I. |
| `api/internal/orders/admin_order_repricing_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-I | Tests de admin_order_repricing couverts par SERVER-I et SERVER-P. |
| `api/internal/orders/admin_order_validation.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme admin_order_validation du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_order_validation_credit_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_validation_credit_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_validation_credit_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_validation_credit couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_validation_http.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_validation_http, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_order_validation_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_validation_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_validation_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_order_validation_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_validation_invoice_test.go` | Go test | Invoices | SIMPLE | SUFFICIENT | SERVER-P + SERVER-L | Tests de admin_order_validation_invoice couverts par SERVER-L et SERVER-P. |
| `api/internal/orders/admin_order_validation_policy_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_order_validation_policy couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_order_validation_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_order_validation_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_orders.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-K | Mécanisme admin_orders du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_orders_cursor.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_orders_cursor, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_orders_cursor_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_cursor_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_cursor_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_cursor_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_cursor_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_orders_cursor couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_dates.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique admin_orders_dates, couvert par le domaine SERVER-K. |
| `api/internal/orders/admin_orders_dates_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_dates couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_filters_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_filters_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_filters_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_orders_filters_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_filters_sql_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_filters_sql couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_http.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme admin_orders_http du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/admin_orders_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_index_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de admin_orders_index_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/admin_orders_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de admin_orders couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/catalog_repository.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-J | Mécanisme catalog_repository du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/catalog_repository_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de catalog_repository_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/catalog_repository_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de catalog_repository couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_customer.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-J | Mécanisme checkout_customer du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/checkout_customer_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-J | Tests de checkout_customer_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_customer_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_customer couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_http_adversarial_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_http_adversarial couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_http_decode.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-J | Mécanisme checkout_http_decode du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/checkout_http_decode_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_http_decode couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_http_dto.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-J | Mécanisme checkout_http_dto du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/checkout_http_dto_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_http_dto couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_http_error.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-J | Fichier mécanique checkout_http_error, couvert par le domaine SERVER-J. |
| `api/internal/orders/checkout_http_error_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-J | Tests de checkout_http_error couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_http_handler.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-J | Mécanisme checkout_http_handler du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/checkout_http_handler_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_http_handler couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_package_v2_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_package_v2_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_pricing.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-I | Mécanisme checkout_pricing du domaine Orders, expliqué par SERVER-I. |
| `api/internal/orders/checkout_pricing_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-I | Tests de checkout_pricing_integration couverts par SERVER-I et SERVER-P. |
| `api/internal/orders/checkout_pricing_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-I | Tests de checkout_pricing couverts par SERVER-I et SERVER-P. |
| `api/internal/orders/checkout_request.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-J | Fichier mécanique checkout_request, couvert par le domaine SERVER-J. |
| `api/internal/orders/checkout_request_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_request couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_retry.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-J | Mécanisme checkout_retry du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/checkout_retry_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_retry couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_service.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-J | Mécanisme checkout_service du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/checkout_service_adversarial_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_service_adversarial couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_service_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_service_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_service_postgresql_adversarial_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_service_postgresql_adversarial couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/checkout_service_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de checkout_service couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/client_orders.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme client_orders du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/client_orders_http.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme client_orders_http du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/client_orders_http_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de client_orders_http couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/client_orders_repository.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme client_orders_repository du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/client_orders_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de client_orders couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/company_shop_checkout_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de company_shop_checkout_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/company_shop_schedule_repository.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique company_shop_schedule_repository, couvert par le domaine SERVER-N. |
| `api/internal/orders/company_shop_schedule_repository_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de company_shop_schedule_repository couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/credit_settlement.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme credit_settlement du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/orders/credit_settlement_integration_test.go` | Go test | Invoices | COMPLEX | COMPLETE | SERVER-P + SERVER-L | Tests de credit_settlement_integration couverts par SERVER-L et SERVER-P. |
| `api/internal/orders/credit_settlement_repository.go` | Go production | Invoices | MODERATE | COMPLETE | SERVER-L | Mécanisme credit_settlement_repository du domaine Invoices, expliqué par SERVER-L. |
| `api/internal/orders/credit_settlement_test.go` | Go test | Invoices | MODERATE | COMPLETE | SERVER-P + SERVER-L | Tests de credit_settlement couverts par SERVER-L et SERVER-P. |
| `api/internal/orders/customer_repository.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-J | Mécanisme customer_repository du domaine Orders, expliqué par SERVER-J. |
| `api/internal/orders/customer_repository_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-J | Tests de customer_repository_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/customer_repository_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de customer_repository couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/delivery.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme delivery du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/orders/delivery_date_exceptions_invariance_integration_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de delivery_date_exceptions_invariance_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/delivery_days_checkout_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-J | Tests de delivery_days_checkout_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/delivery_exceptions_checkout_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de delivery_exceptions_checkout_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/delivery_repository.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme delivery_repository du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/orders/delivery_repository_integration_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de delivery_repository_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/delivery_repository_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de delivery_repository couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/delivery_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de delivery couverts par SERVER-N et SERVER-P. |
| `api/internal/orders/errors.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique errors, couvert par le domaine SERVER-K. |
| `api/internal/orders/idempotency.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-J | Fichier mécanique idempotency, couvert par le domaine SERVER-J. |
| `api/internal/orders/idempotency_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-J | Fichier mécanique idempotency_repository, couvert par le domaine SERVER-J. |
| `api/internal/orders/idempotency_repository_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de idempotency_repository_integration couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/idempotency_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-J | Tests de idempotency couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/invoice_collision_integration_test.go` | Go test | Invoices | SIMPLE | SUFFICIENT | SERVER-P + SERVER-L | Tests de invoice_collision_integration couverts par SERVER-L et SERVER-P. |
| `api/internal/orders/invoice_failure_integration_test.go` | Go test | Invoices | SIMPLE | SUFFICIENT | SERVER-P + SERVER-L | Tests de invoice_failure_integration couverts par SERVER-L et SERVER-P. |
| `api/internal/orders/invoice_validation_integration_test.go` | Go test | Invoices | COMPLEX | COMPLETE | SERVER-P + SERVER-L | Tests de invoice_validation_integration couverts par SERVER-L et SERVER-P. |
| `api/internal/orders/models.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-K | Mécanisme models du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/models_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de models couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/money.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-I | Mécanisme money du domaine Orders, expliqué par SERVER-I. |
| `api/internal/orders/money_rounding_policy_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-I | Tests de money_rounding_policy_integration couverts par SERVER-I et SERVER-P. |
| `api/internal/orders/money_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-I | Tests de money couverts par SERVER-I et SERVER-P. |
| `api/internal/orders/order_customer_type_contract_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de order_customer_type_contract_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_customer_type_contract_latest_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de order_customer_type_contract_latest_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_customer_type_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de order_customer_type_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_event.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique order_event, couvert par le domaine SERVER-K. |
| `api/internal/orders/order_event_repository.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique order_event_repository, couvert par le domaine SERVER-K. |
| `api/internal/orders/order_event_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de order_event couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_number.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-J | Fichier mécanique order_number, couvert par le domaine SERVER-J. |
| `api/internal/orders/order_number_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-J | Tests de order_number couverts par SERVER-J et SERVER-P. |
| `api/internal/orders/order_reader.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme order_reader du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/order_reader_integration_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de order_reader_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_reader_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de order_reader couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_repository.go` | Go production | Orders | COMPLEX | COMPLETE | SERVER-K | Mécanisme order_repository du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/order_repository_integration_test.go` | Go test | Orders | COMPLEX | COMPLETE | SERVER-P + SERVER-K | Tests de order_repository_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/order_repository_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de order_repository couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/quantity.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-I | Mécanisme quantity du domaine Orders, expliqué par SERVER-I. |
| `api/internal/orders/quantity_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-I | Tests de quantity couverts par SERVER-I et SERVER-P. |
| `api/internal/orders/shop_access.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme shop_access du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/shop_access_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de shop_access_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/shop_access_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de shop_access couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/shop_status_handler.go` | Go production | Orders | MODERATE | COMPLETE | SERVER-K | Mécanisme shop_status_handler du domaine Orders, expliqué par SERVER-K. |
| `api/internal/orders/shop_status_handler_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de shop_status_handler couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/test_database_isolation_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de test_database_isolation couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/transaction.go` | Go production | Orders | SIMPLE | SUFFICIENT | SERVER-K | Fichier mécanique transaction, couvert par le domaine SERVER-K. |
| `api/internal/orders/transaction_test.go` | Go test | Orders | MODERATE | COMPLETE | SERVER-P + SERVER-K | Tests de transaction couverts par SERVER-K et SERVER-P. |
| `api/internal/orders/ttc_cash_rounding_integration_test.go` | Go test | Orders | SIMPLE | SUFFICIENT | SERVER-P + SERVER-K | Tests de ttc_cash_rounding_integration couverts par SERVER-K et SERVER-P. |
| `api/internal/packaging/handler.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique handler, couvert par le domaine SERVER-H. |
| `api/internal/packaging/handler_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de handler couverts par SERVER-H et SERVER-P. |
| `api/internal/packaging/ledger.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique ledger, couvert par le domaine SERVER-H. |
| `api/internal/packaging/ledger_handler.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme ledger_handler du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/packaging/ledger_handler_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de ledger_handler couverts par SERVER-H et SERVER-P. |
| `api/internal/packaging/ledger_repository.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme ledger_repository du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/packaging/ledger_repository_integration_test.go` | Go test | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-P + SERVER-H | Tests de ledger_repository_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/packaging/ledger_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de ledger couverts par SERVER-H et SERVER-P. |
| `api/internal/packaging/models.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique models, couvert par le domaine SERVER-H. |
| `api/internal/packaging/repository.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique repository, couvert par le domaine SERVER-H. |
| `api/internal/packaging/repository_integration_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de repository_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/passwordtokens/delivery.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique delivery, couvert par le domaine SERVER-D. |
| `api/internal/passwordtokens/delivery_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de delivery couverts par SERVER-D et SERVER-P. |
| `api/internal/passwordtokens/handler.go` | Go production | Auth | MODERATE | COMPLETE | SERVER-D | Mécanisme handler du domaine Auth, expliqué par SERVER-D. |
| `api/internal/passwordtokens/handler_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de handler couverts par SERVER-D et SERVER-P. |
| `api/internal/passwordtokens/model.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique model, couvert par le domaine SERVER-D. |
| `api/internal/passwordtokens/repository.go` | Go production | Auth | COMPLEX | COMPLETE | SERVER-D | Mécanisme repository du domaine Auth, expliqué par SERVER-D. |
| `api/internal/passwordtokens/repository_integration_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de repository_integration couverts par SERVER-D et SERVER-P. |
| `api/internal/passwordtokens/secret.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique secret, couvert par le domaine SERVER-D. |
| `api/internal/passwordtokens/secret_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de secret couverts par SERVER-D et SERVER-P. |
| `api/internal/passwordtokens/service.go` | Go production | Auth | MODERATE | COMPLETE | SERVER-D | Mécanisme service du domaine Auth, expliqué par SERVER-D. |
| `api/internal/passwordtokens/service_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de service couverts par SERVER-D et SERVER-P. |
| `api/internal/products/admin_active.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_active, couvert par le domaine SERVER-G. |
| `api/internal/products/admin_active_handler.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_active_handler, couvert par le domaine SERVER-G. |
| `api/internal/products/admin_create.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme admin_create du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/admin_create_handler.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme admin_create_handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/admin_list.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_list, couvert par le domaine SERVER-G. |
| `api/internal/products/admin_list_handler.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme admin_list_handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/admin_list_repository.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_list_repository, couvert par le domaine SERVER-G. |
| `api/internal/products/admin_publication.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme admin_publication du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/admin_publication_handler.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_publication_handler, couvert par le domaine SERVER-G. |
| `api/internal/products/admin_update.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_update, couvert par le domaine SERVER-G. |
| `api/internal/products/admin_update_handler.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique admin_update_handler, couvert par le domaine SERVER-G. |
| `api/internal/products/default_image.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique default_image, couvert par le domaine SERVER-G. |
| `api/internal/products/export.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme export du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/export_handler.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique export_handler, couvert par le domaine SERVER-G. |
| `api/internal/products/export_handler_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de export_handler couverts par SERVER-G et SERVER-P. |
| `api/internal/products/export_integration_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de export_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/filedeletion_integration_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de filedeletion_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/handler.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/handler_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de handler_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/handler_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de handler couverts par SERVER-G et SERVER-P. |
| `api/internal/products/image_handler_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de image_handler couverts par SERVER-G et SERVER-P. |
| `api/internal/products/image_read_handler_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de image_read_handler couverts par SERVER-G et SERVER-P. |
| `api/internal/products/image_service_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de image_service couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_apply.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique import_apply, couvert par le domaine SERVER-G. |
| `api/internal/products/import_apply_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de import_apply_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_apply_repository.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme import_apply_repository du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/import_apply_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de import_apply couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_idempotency.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme import_idempotency du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/import_idempotency_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de import_idempotency_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_idempotency_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de import_idempotency couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_validate.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme import_validate du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/import_validate_handler.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme import_validate_handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/import_validate_handler_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de import_validate_handler couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_validate_integration_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de import_validate_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_validate_repository.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme import_validate_repository du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/import_validate_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de import_validate couverts par SERVER-G et SERVER-P. |
| `api/internal/products/import_validate_v2_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de import_validate_v2 couverts par SERVER-G et SERVER-P. |
| `api/internal/products/model.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique model, couvert par le domaine SERVER-G. |
| `api/internal/products/mutation.go` | Go production | Catalog/Products | MODERATE | COMPLETE | SERVER-G | Mécanisme mutation du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/mutation_repository_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de mutation_repository couverts par SERVER-G et SERVER-P. |
| `api/internal/products/mutation_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de mutation couverts par SERVER-G et SERVER-P. |
| `api/internal/products/promotion_price_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de promotion_price_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/repository.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme repository du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/repository_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de repository_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/products/repository_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de repository couverts par SERVER-G et SERVER-P. |
| `api/internal/products/repository_update_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de repository_update couverts par SERVER-G et SERVER-P. |
| `api/internal/products/service.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme service du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/products/service_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de service couverts par SERVER-G et SERVER-P. |
| `api/internal/profile/handler.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique handler, couvert par le domaine SERVER-F. |
| `api/internal/profile/handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de handler couverts par SERVER-F et SERVER-P. |
| `api/internal/profile/model.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique model, couvert par le domaine SERVER-F. |
| `api/internal/profile/repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique repository, couvert par le domaine SERVER-F. |
| `api/internal/profile/repository_integration_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de repository_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/profile/repository_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de repository couverts par SERVER-F et SERVER-P. |
| `api/internal/profile/service.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique service, couvert par le domaine SERVER-F. |
| `api/internal/profile/service_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de service couverts par SERVER-F et SERVER-P. |
| `api/internal/promotions/admin_audience_repository.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme admin_audience_repository du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/admin_handler.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme admin_handler du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/admin_model.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique admin_model, couvert par le domaine SERVER-H. |
| `api/internal/promotions/admin_repository.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme admin_repository du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/admin_service.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme admin_service du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/admin_service_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de admin_service couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/admin_sql_injection_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de admin_sql_injection couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/handler.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme handler du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/handler_test.go` | Go test | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-P + SERVER-H | Tests de handler couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/http_integration_test.go` | Go test | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-P + SERVER-H | Tests de http_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/model.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique model, couvert par le domaine SERVER-H. |
| `api/internal/promotions/pricing.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique pricing, couvert par le domaine SERVER-H. |
| `api/internal/promotions/pricing_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de pricing couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/repository.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme repository du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/repository_integration_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de repository_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/repository_test.go` | Go test | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-P + SERVER-H | Tests de repository couverts par SERVER-H et SERVER-P. |
| `api/internal/promotions/service.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme service du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/promotions/service_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de service couverts par SERVER-H et SERVER-P. |
| `api/internal/ratelimit/memory.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique memory, couvert par le domaine SERVER-D. |
| `api/internal/ratelimit/memory_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de memory couverts par SERVER-D et SERVER-P. |
| `api/internal/schedule/handler.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme handler du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/schedule/handler_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de handler couverts par SERVER-N et SERVER-P. |
| `api/internal/schedule/model.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique model, couvert par le domaine SERVER-N. |
| `api/internal/schedule/opening.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique opening, couvert par le domaine SERVER-N. |
| `api/internal/schedule/opening_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de opening couverts par SERVER-N et SERVER-P. |
| `api/internal/schedule/repository.go` | Go production | Settings/Delivery | COMPLEX | COMPLETE | SERVER-N | Mécanisme repository du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/schedule/repository_integration_test.go` | Go test | Settings/Delivery | COMPLEX | COMPLETE | SERVER-P + SERVER-N | Tests de repository_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/schedule/service.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique service, couvert par le domaine SERVER-N. |
| `api/internal/schedule/service_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de service couverts par SERVER-N et SERVER-P. |
| `api/internal/sessions/csrf.go` | Go production | Auth | SIMPLE | SUFFICIENT | SERVER-D | Fichier mécanique csrf, couvert par le domaine SERVER-D. |
| `api/internal/sessions/csrf_test.go` | Go test | Auth | SIMPLE | SUFFICIENT | SERVER-P + SERVER-D | Tests de csrf couverts par SERVER-D et SERVER-P. |
| `api/internal/sessions/repository.go` | Go production | Auth | COMPLEX | COMPLETE | SERVER-D | Mécanisme repository du domaine Auth, expliqué par SERVER-D. |
| `api/internal/sessions/repository_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de repository couverts par SERVER-D et SERVER-P. |
| `api/internal/sessions/service.go` | Go production | Auth | COMPLEX | COMPLETE | SERVER-D | Mécanisme service du domaine Auth, expliqué par SERVER-D. |
| `api/internal/sessions/service_test.go` | Go test | Auth | COMPLEX | COMPLETE | SERVER-P + SERVER-D | Tests de service couverts par SERVER-D et SERVER-P. |
| `api/internal/sessions/throttle_integration_test.go` | Go test | Auth | MODERATE | COMPLETE | SERVER-P + SERVER-D | Tests de throttle_integration couverts par SERVER-D et SERVER-P. |
| `api/internal/settings/handler.go` | Go production | Settings/Delivery | COMPLEX | COMPLETE | SERVER-N | Mécanisme handler du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/settings/handler_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de handler couverts par SERVER-N et SERVER-P. |
| `api/internal/settings/model.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique model, couvert par le domaine SERVER-N. |
| `api/internal/settings/model_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de model couverts par SERVER-N et SERVER-P. |
| `api/internal/settings/repository.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme repository du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/settings/repository_integration_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de repository_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/settings/service.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme service du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/settings/service_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de service couverts par SERVER-N et SERVER-P. |
| `api/internal/shopexceptions/handler.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme handler du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/shopexceptions/handler_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de handler couverts par SERVER-N et SERVER-P. |
| `api/internal/shopexceptions/model.go` | Go production | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-N | Fichier mécanique model, couvert par le domaine SERVER-N. |
| `api/internal/shopexceptions/repository.go` | Go production | Settings/Delivery | COMPLEX | COMPLETE | SERVER-N | Mécanisme repository du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/shopexceptions/repository_integration_test.go` | Go test | Settings/Delivery | MODERATE | COMPLETE | SERVER-P + SERVER-N | Tests de repository_integration couverts par SERVER-N et SERVER-P. |
| `api/internal/shopexceptions/service.go` | Go production | Settings/Delivery | MODERATE | COMPLETE | SERVER-N | Mécanisme service du domaine Settings/Delivery, expliqué par SERVER-N. |
| `api/internal/shopexceptions/service_test.go` | Go test | Settings/Delivery | SIMPLE | SUFFICIENT | SERVER-P + SERVER-N | Tests de service couverts par SERVER-N et SERVER-P. |
| `api/internal/stock/adjust_handler.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme adjust_handler du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/stock/adjust_handler_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de adjust_handler couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/adjustment_integration_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de adjustment_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/handler.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme handler du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/stock/handler_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de handler couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/model.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique model, couvert par le domaine SERVER-H. |
| `api/internal/stock/movements_handler.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme movements_handler du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/stock/movements_handler_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de movements_handler couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/movements_model.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique movements_model, couvert par le domaine SERVER-H. |
| `api/internal/stock/movements_repository.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique movements_repository, couvert par le domaine SERVER-H. |
| `api/internal/stock/movements_repository_integration_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de movements_repository_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/quantity.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique quantity, couvert par le domaine SERVER-H. |
| `api/internal/stock/quantity_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de quantity couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/repository.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme repository du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/stock/repository_integration_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de repository_integration couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/repository_sql_injection_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de repository_sql_injection couverts par SERVER-H et SERVER-P. |
| `api/internal/stock/service.go` | Go production | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-H | Fichier mécanique service, couvert par le domaine SERVER-H. |
| `api/internal/stock/service_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de service couverts par SERVER-H et SERVER-P. |
| `api/internal/storage/document.go` | Go production | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-H | Mécanisme document du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/storage/document_test.go` | Go test | Stock/Promotions/Packaging | SIMPLE | SUFFICIENT | SERVER-P + SERVER-H | Tests de document couverts par SERVER-H et SERVER-P. |
| `api/internal/storage/image.go` | Go production | Stock/Promotions/Packaging | COMPLEX | COMPLETE | SERVER-H | Mécanisme image du domaine Stock/Promotions/Packaging, expliqué par SERVER-H. |
| `api/internal/storage/image_test.go` | Go test | Stock/Promotions/Packaging | MODERATE | COMPLETE | SERVER-P + SERVER-H | Tests de image couverts par SERVER-H et SERVER-P. |
| `api/internal/subcategories/handler.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme handler du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/subcategories/handler_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de handler couverts par SERVER-G et SERVER-P. |
| `api/internal/subcategories/model.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique model, couvert par le domaine SERVER-G. |
| `api/internal/subcategories/repository.go` | Go production | Catalog/Products | COMPLEX | COMPLETE | SERVER-G | Mécanisme repository du domaine Catalog/Products, expliqué par SERVER-G. |
| `api/internal/subcategories/repository_integration_test.go` | Go test | Catalog/Products | COMPLEX | COMPLETE | SERVER-P + SERVER-G | Tests de repository_integration couverts par SERVER-G et SERVER-P. |
| `api/internal/subcategories/repository_test.go` | Go test | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-P + SERVER-G | Tests de repository couverts par SERVER-G et SERVER-P. |
| `api/internal/subcategories/service.go` | Go production | Catalog/Products | SIMPLE | SUFFICIENT | SERVER-G | Fichier mécanique service, couvert par le domaine SERVER-G. |
| `api/internal/subcategories/service_test.go` | Go test | Catalog/Products | MODERATE | COMPLETE | SERVER-P + SERVER-G | Tests de service couverts par SERVER-G et SERVER-P. |
| `api/internal/testdb/isolated.go` | Go production | Tests | COMPLEX | COMPLETE | SERVER-P | Mécanisme isolated du domaine Tests, expliqué par SERVER-P. |
| `api/internal/testdb/isolated_test.go` | Go test | Tests | SIMPLE | SUFFICIENT | SERVER-P | Tests de isolated couverts par SERVER-P et SERVER-P. |
| `api/internal/users/admin.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin, couvert par le domaine SERVER-F. |
| `api/internal/users/admin_activation.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_activation, couvert par le domaine SERVER-F. |
| `api/internal/users/admin_activation_handler.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_activation_handler, couvert par le domaine SERVER-F. |
| `api/internal/users/admin_activation_handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_activation_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_activation_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_activation_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_activation_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_activation_repository, couvert par le domaine SERVER-F. |
| `api/internal/users/admin_activation_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_activation couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_create.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_create du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/users/admin_create_handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_create_handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/users/admin_create_handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_create_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_create_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_create_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_create_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_create_repository, couvert par le domaine SERVER-F. |
| `api/internal/users/admin_create_repository_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_create_repository couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_create_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_create couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_detail.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_detail du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/users/admin_detail_handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_detail_handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/users/admin_detail_handler_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_detail_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_detail_integration_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de admin_detail_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_detail_repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique admin_detail_repository, couvert par le domaine SERVER-F. |
| `api/internal/users/admin_detail_repository_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_detail_repository couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_detail_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_detail couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_handler.go` | Go production | Users/Companies | MODERATE | COMPLETE | SERVER-F | Mécanisme admin_handler du domaine Users/Companies, expliqué par SERVER-F. |
| `api/internal/users/admin_handler_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_handler couverts par SERVER-F et SERVER-P. |
| `api/internal/users/admin_sql_injection_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de admin_sql_injection couverts par SERVER-F et SERVER-P. |
| `api/internal/users/email.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique email, couvert par le domaine SERVER-F. |
| `api/internal/users/email_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de email couverts par SERVER-F et SERVER-P. |
| `api/internal/users/invariants_integration_test.go` | Go test | Users/Companies | SIMPLE | SUFFICIENT | SERVER-P + SERVER-F | Tests de invariants_integration couverts par SERVER-F et SERVER-P. |
| `api/internal/users/repository.go` | Go production | Users/Companies | SIMPLE | SUFFICIENT | SERVER-F | Fichier mécanique repository, couvert par le domaine SERVER-F. |
| `api/internal/users/repository_test.go` | Go test | Users/Companies | MODERATE | COMPLETE | SERVER-P + SERVER-F | Tests de repository couverts par SERVER-F et SERVER-P. |
| `api/migrations/001_extensions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 001_extensions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/002_types.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 002_types, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/003_users.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 003_users, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/004_companies.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 004_companies, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/005_company_employee_permissions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 005_company_employee_permissions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/006_categories.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 006_categories, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/007_subcategories.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 007_subcategories, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/008_products.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 008_products, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/009_product_promotions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 009_product_promotions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/010_stocks.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 010_stocks, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/011_1_fix_stock_movements_product_history.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 011_1_fix_stock_movements_product_history, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/011_stock_movements.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 011_stock_movements, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/012_orders.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 012_orders, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/013_order_items.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 013_order_items, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/014_order_events.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 014_order_events, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/015_tax_categories.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 015_tax_categories, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/016_invoices.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 016_invoices, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/017_invoice_items.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 017_invoice_items, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/018_invoice_vat_summaries.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 018_invoice_vat_summaries, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/019_store_settings.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 019_store_settings, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/020_delivery_days.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 020_delivery_days, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/021_store_hours.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 021_store_hours, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/022_crate_types.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 022_crate_types, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/023_crate_movements.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 023_crate_movements, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/024_claims.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 024_claims, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/025_claim_outcomes.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 025_claim_outcomes, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/026_refunds.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 026_refunds, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/027_credit_notes.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 027_credit_notes, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/028_credit_note_usages.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 028_credit_note_usages, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/029_replacements.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 029_replacements, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/030_store_exceptions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 030_store_exceptions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/031_seed_initial_data.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 031_seed_initial_data, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/032_fix_claim_outcome_unique.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 032_fix_claim_outcome_unique, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/033_create_schema_migrations.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 033_create_schema_migrations, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/034_create_sessions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 034_create_sessions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/035_enforce_category_name.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 035_enforce_category_name, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/036_enforce_subcategory_name.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 036_enforce_subcategory_name, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/037_enforce_product_category_relationship.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 037_enforce_product_category_relationship, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/038_migrate_products_to_tax_categories.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 038_migrate_products_to_tax_categories, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/039_enforce_product_field_integrity.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 039_enforce_product_field_integrity, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/040_complete_product_history_snapshots.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 040_complete_product_history_snapshots, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/041_create_file_deletion_outbox.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 041_create_file_deletion_outbox, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/042_enforce_product_promotions.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 042_enforce_product_promotions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/043_add_company_main_account.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 043_add_company_main_account, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/044_enforce_company_main_account.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 044_enforce_company_main_account, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/045_prepare_orders_checkout.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 045_prepare_orders_checkout, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/046_preserve_exact_order_invoice_money.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 046_preserve_exact_order_invoice_money, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/047_link_sales_and_protect_pending_products.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 047_link_sales_and_protect_pending_products, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/048_enforce_single_store_settings.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 048_enforce_single_store_settings, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/049_align_order_item_line_total.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 049_align_order_item_line_total, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/050_add_order_item_events.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 050_add_order_item_events, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/051_structure_order_item_events.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 051_structure_order_item_events, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/052_add_seller_settings_and_invoice_snapshot.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 052_add_seller_settings_and_invoice_snapshot, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/053_add_invoice_pdf_integrity.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 053_add_invoice_pdf_integrity, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/054_add_payment_received_order_event.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 054_add_payment_received_order_event, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/055_enforce_user_identity_invariants.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 055_enforce_user_identity_invariants, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/056_store_hours_multi_ranges.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 056_store_hours_multi_ranges, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/057_create_delivery_date_exceptions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 057_create_delivery_date_exceptions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/058_drop_legacy_store_exceptions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 058_drop_legacy_store_exceptions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/059_create_company_shop_date_exceptions.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 059_create_company_shop_date_exceptions, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/060_migrate_crates_to_packaging.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 060_migrate_crates_to_packaging, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/061_add_invoice_document_policy.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 061_add_invoice_document_policy, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/062_add_catalog_audiences_and_publications.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 062_add_catalog_audiences_and_publications, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/063_round_order_totals_to_five_cents.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 063_round_order_totals_to_five_cents, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/064_add_ttc_cash_rounding.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 064_add_ttc_cash_rounding, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/065_add_password_invitation_and_reset.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 065_add_password_invitation_and_reset, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/066_harden_claims_foundation.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 066_harden_claims_foundation, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/067_materialize_claim_credit_notes.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 067_materialize_claim_credit_notes, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/068_add_credit_note_settlement.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 068_add_credit_note_settlement, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/069_materialize_claim_replacements.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 069_materialize_claim_replacements, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/070_add_taxonomy_display_order.sql` | Migration SQL | Core/Infra | MODERATE | COMPLETE | SERVER-E | Évolution de schéma 070_add_taxonomy_display_order, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/071_add_quantity_v2_foundation.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 071_add_quantity_v2_foundation, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/072_add_promotion_minimum_quantity.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 072_add_promotion_minimum_quantity, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/073_add_order_customer_type.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 073_add_order_customer_type, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/074_set_order_customer_type_not_null.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 074_set_order_customer_type_not_null, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/075_add_orders_created_at_id_index.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 075_add_orders_created_at_id_index, couverte par SERVER-E et le chapitre métier. |
| `api/migrations/076_add_product_import_idempotency.sql` | Migration SQL | Core/Infra | SIMPLE | SUFFICIENT | SERVER-E | Évolution de schéma 076_add_product_import_idempotency, couverte par SERVER-E et le chapitre métier. |
| `deploy/Caddyfile` | Deploy/config | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage deploy/config couvert par SERVER-O. |
| `deploy/README.md` | Deploy/config | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage deploy/config couvert par SERVER-O. |
| `deploy/caddy_config_test.py` | Ops test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |
| `deploy/production.env.example` | Deploy/config | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage deploy/config couvert par SERVER-O. |
| `ops/macos/com.foodshop.backup-monitor.plist.example` | Deploy/config | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage deploy/config couvert par SERVER-O. |
| `ops/macos/com.foodshop.postgres-backup.plist.example` | Deploy/config | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage deploy/config couvert par SERVER-O. |
| `ops/macos/com.foodshop.restore-test.plist.example` | Deploy/config | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage deploy/config couvert par SERVER-O. |
| `perf/.env.example` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/README.md` | Performance | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/catalog.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/checkout-distinct.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/checkout-hot.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/idle.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/images-direct.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/images.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/lib.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/k6/orders-read.js` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/scripts/collect.py` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/scripts/harness.py` | Performance | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/scripts/report.py` | Performance | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/scripts/reset.py` | Performance | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/scripts/seed.py` | Performance | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage performance couvert par SERVER-O. |
| `perf/tests/test_harness.py` | Ops test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |
| `scripts/backup-foodshop.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/backup-postgres.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/backup-storage.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/check-foodshop-backup.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/check-postgres-backup.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/monitor-foodshop-backups.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/order-customer-type-backfill.py` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/test-foodshop-restore.sh` | Script operationnel | Communication/Ops | MODERATE | COMPLETE | SERVER-O | Outillage script operationnel couvert par SERVER-O. |
| `scripts/tests/backup-foodshop-test.sh` | Ops test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |
| `scripts/tests/backup-storage-test.sh` | Ops test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |
| `scripts/tests/monitor-foodshop-backups-test.sh` | Ops test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |
| `scripts/tests/order-customer-type-backfill-test.py` | Ops test | Communication/Ops | SIMPLE | SUFFICIENT | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |
| `scripts/tests/test-foodshop-restore-test.sh` | Ops test | Communication/Ops | MODERATE | COMPLETE | SERVER-P + SERVER-O | Outillage ops test couvert par SERVER-O. |

## Contrôles de cohérence

- Entrées uniques : **681**.
- Doublons : **0**.
- Entrées fantômes : **0**.
- Fichiers pertinents absents : **0** selon le périmètre défini ci-dessus.
- `PARTIAL` : **0**.
- `MISSING` : **0**.
