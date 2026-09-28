// Package profile fournit la projection en lecture seule du profil Individual.
// Il reste distinct de l'identité Auth, qui ne transporte que les informations
// nécessaires à l'authentification et à l'autorisation.
package profile

// Profile contient uniquement les données personnelles actuelles autorisées par
// GET /profile. Il est distinct d'Identity, limitée à la sécurité de la requête,
// et des snapshots déjà enregistrés dans l'historique des commandes.
// Les pointeurs reproduisent les colonnes nullable du schéma PostgreSQL.
type Profile struct {
	CustomerNumber *string
	FirstName      string
	LastName       string
	Email          string
	Phone          *string
	Address        *string
	PostalCode     *string
	Locality       *string
	Country        *string
}

// Identity est la partie de l'identité de session nécessaire au cas d'usage.
type Identity struct {
	UserID       int64
	Role         string
	CustomerType string
}
