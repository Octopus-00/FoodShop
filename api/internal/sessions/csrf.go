package sessions

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
)

// ErrInvalidCSRFToken regroupe les entrées malformées et les secrets incorrects,
// sans révéler la valeur présentée ni le hash attendu.
var ErrInvalidCSRFToken = errors.New("invalid CSRF token")

// Une empreinte stockée de mauvaise taille est une incohérence interne,
// distincte d'un refus du secret client, comme errInconsistentSession.
var errInvalidCSRFHash = errors.New("invalid stored CSRF hash")

// verifyCSRFToken ne lit ni base ni horloge et ne modifie aucun argument.
func verifyCSRFToken(token string, expectedHash []byte) error {
	// SHA-256 produit 32 octets. Vérifier d'abord l'état interne évite de
	// masquer une empreinte corrompue derrière une erreur d'entrée client.
	if len(expectedHash) != sha256.Size {
		return errInvalidCSRFHash
	}
	// Create génère deux secrets indépendants de 32 octets (256 bits), dont
	// l'encodage Base64URL Raw occupe 43 caractères sans padding.
	// Leur format étant identique, le helper de service.go est réutilisé :
	// Strict vérifie les bits de fin, le réencodage exclut les formes non
	// canoniques (dont les retours ligne), puis SHA-256 porte sur les octets
	// BRUTS décodés, jamais sur le texte Base64. Aucune normalisation.
	digest, err := hashSessionToken(token)
	if err != nil {
		return ErrInvalidCSRFToken
	}
	// Les deux empreintes ont la même taille : le temps de cette comparaison
	// ne dépend pas du premier octet différent. Cela ne rend pas tout le flux
	// de validation constant en temps.
	if subtle.ConstantTimeCompare(digest[:], expectedHash) != 1 {
		return ErrInvalidCSRFToken
	}
	return nil
}
