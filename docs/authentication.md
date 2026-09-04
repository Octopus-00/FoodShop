# Cycle d'authentification FoodShop

Ce document décrit l'implémentation validée au commit
`092103d31e633e3ab1e3b4a55cbacabde7f4d9c7`.
FoodShop utilise des sessions serveur stockées dans PostgreSQL, sans JWT.

## Vue d'ensemble

Le schéma se lit de haut en bas. Il représente une connexion réussie, suivie
d'une consultation de l'identité, puis d'une déconnexion réussie.

```text
POST /auth/login
  |
  v
Authentification : utilisateur + Argon2id + compte actif
  |
  v
Creation d'une session PostgreSQL
  |
  v
Cookie HttpOnly envoye au navigateur + reponse 200
  |
  v
GET /auth/me avec le cookie
  |
  v
Validation de session -> identite dans le contexte -> reponse 200
  |
  v
POST /auth/logout avec le cookie
  |
  v
Revocation PostgreSQL -> revoked_at renseigne
  |
  v
Suppression du cookie -> 204 No Content
  |
  v
Reutilisation manuelle de l'ancien token
  |
  v
GET /auth/me -> session revoquee -> 401 Unauthorized
```

## POST /auth/login : ouvrir une session

La route est publique. Le handler vérifie le JSON d'entrée contenant les champs
`email` et `password`, puis appelle le service d'authentification.

1. `users.Repository.FindByEmail` recherche l'utilisateur dans `users` avec une
   requête SQL paramétrée. L'email n'est pas normalisé par le repository.
2. `auth.Service.Authenticate` appelle le vérificateur `auth.VerifyPassword`.
   Celui-ci vérifie le mot de passe reçu contre `password_hash` avec Argon2id.
3. Le service exige un utilisateur existant, un mot de passe correct et un compte
   `active = true`. Ces trois causes de refus partagent la réponse publique
   `401 invalid_credentials`. Un utilisateur absent déclenche une vérification
   contre une empreinte factice pour réduire les différences évidentes de coût.
4. Après authentification, le handler appelle `sessions.Service.Create` avec
   l'identifiant utilisateur. Le service génère un token de session aléatoire de
   32 octets et transmet son hash SHA-256 au repository pour stockage PostgreSQL.
5. La session commence avec `created_at = last_seen_at`, `revoked_at = NULL` et
   `expires_at = created_at + 8 heures`. Cette durée est une limite absolue :
   l'activité ne repousse pas `expires_at`.
6. Seulement après la persistance, le handler émet le cookie HttpOnly et une
   réponse JSON 200. Le JSON contient `user` avec `id` sous forme de chaîne,
   `email`, `first_name`, `last_name`, `role` et `customer_type`.

Le token de session est encodé en Base64URL sans remplissage pour le cookie.
Il n'apparaît pas dans le JSON, qui ne contient ni mot de passe ni hash.
La réponse porte `Cache-Control: no-store`.

Le service génère aussi un secret CSRF indépendant et stocke son hash dans
`csrf_token_hash`. Le handler Login ne transmet pas ce secret au client ; sa
présence en base ne signifie pas qu'une protection CSRF complète est en place.

## Cookie : conserver la référence de session

Le navigateur conserve le token dans un cookie. `auth.CookieConfig.Name()`
centralise le nom utilisé par Login, le middleware et Logout.

### Production

| Attribut | Valeur et rôle |
|---|---|
| Nom | `__Host-foodshop_session` |
| `HttpOnly` | Empêche la lecture du cookie par JavaScript |
| `Secure` | Réserve son envoi à HTTPS |
| `SameSite` | `Lax`, limite certains envois intersites |
| `Path` | `/`, couvre les chemins de l'application |
| `Domain` | Absent, cookie limité à l'hôte qui l'émet |
| `Expires` | Date d'expiration renvoyée par le service de sessions |

La configuration par défaut conserve ce mode sécurisé.

### Mode local explicite

Uniquement lorsque `CookieConfig.LocalHTTP` est explicitement activé, le nom
devient `foodshop_session` et `Secure=false`. `HttpOnly`, `SameSite=Lax`, `Path=/`
et l'absence de Domain sont conservés. Ce mode n'est pas déduit automatiquement
du protocole de la requête.

## Navigateur, API et PostgreSQL

```text
Navigateur                 API Go                         PostgreSQL
-----------                ------                         ----------
Cookie HttpOnly   <------  Token genere au Login
token en Base64URL         |
                          +-- SHA-256 des octets bruts --> sessions.token_hash

Cookie            ------> Decodage puis SHA-256     ----> Recherche par hash
                          Validation / revocation   <---- Etat de la session
JSON ou           <------ Reponse HTTP
suppression cookie
```

Le secret original est conservé côté client sous forme encodée dans le cookie.
L'API le manipule temporairement en mémoire pour l'émettre, le valider ou le
révoquer ; PostgreSQL conserve son hash, jamais le token original. Base64URL est
un encodage réversible, tandis que SHA-256 produit l'empreinte utilisée pour la
recherche. Le hash est calculé sur les octets décodés, pas sur le texte Base64URL.

## GET /auth/me : lire l'identité courante

Le routeur protège cette route avec `RequireAuthentication`. Le middleware exige
exactement un cookie du nom attendu, avec une valeur non vide, puis appelle
`sessions.Service.Validate`.

La validation contrôle le format canonique du token, retrouve la session par son
hash et vérifie notamment qu'elle n'est pas révoquée, que l'utilisateur est actif,
que l'expiration absolue n'est pas atteinte et que l'inactivité reste inférieure
à 30 minutes.

Un unique instant `now`, capturé au début de `Validate`, sert aux contrôles
d'expiration et d'inactivité. `TouchIfValid` recontrôle notamment la révocation et
l'état actif de l'utilisateur lors de la mise à jour. `GREATEST` empêche
`last_seen_at` de reculer ; `expires_at` reste inchangé.

Après validation et mise à jour conditionnelle réussies, le middleware place une
`sessions.Identity` dans le contexte de la requête. `Handler.Me` lit cette identité
avec `IdentityFromContext` et retourne `user` avec `id` en chaîne, `email`, `role`
et `customer_type`. Il ne relit lui-même ni cookie ni PostgreSQL.

Une session révoquée reçoit `401 unauthorized`, avec le message générique
« Authentification requise. ». Une panne technique reçoit une erreur 500
générique. Ces réponses ne révèlent pas les détails internes et portent
`Cache-Control: no-store`. Le motif GET accepte également HEAD et conserve la
protection par le middleware.

## POST /auth/logout : révoquer puis supprimer le cookie

Cette route POST appelle directement `Handler.Logout`, volontairement sans
`RequireAuthentication`. Une session expirée, inactive ou associée à un compte
désactivé doit aussi pouvoir être révoquée et permettre le nettoyage du cookie.

Le handler lit directement les cookies avec `CookiesNamed(CookieConfig.Name())`.
Pour un unique cookie non vide, il appelle `sessions.Service.Revoke`. Le service
décode le token, calcule son hash et appelle `Repository.RevokeByTokenHash`.

Le repository renseigne `revoked_at` uniquement si cette colonne est encore NULL.
La ligne reste présente : seule sa révocation change, sans modifier `created_at`,
`expires_at` ou `last_seen_at`. Logout n'appelle ni `Validate` ni `TouchIfValid`.

Après le retour de Revoke sans erreur technique, le handler émet le cookie de
suppression puis `204 No Content`, sans corps ni Content-Type, avec
`Cache-Control: no-store`.

Le cookie de suppression reprend le nom, le chemin et les attributs du mode
utilisé. Sa valeur est vide, `MaxAge=-1` produit `Max-Age=0` sur le réseau, et
`Expires` est fixé au 1er janvier 1970 à 00:00:01 UTC. Aucun ancien token n'est
réémis.

| Situation | Réponse |
|---|---|
| Cookie absent, vide ou autre nom uniquement | 204 et suppression défensive du cookie attendu |
| Token malformé | 204 et suppression |
| Session inconnue ou déjà révoquée | 204 et suppression |
| Session expirée ou inactive, compte désactivé | Révocation possible, puis 204 et suppression |
| Cookies attendus dupliqués, même identiques | 400 `invalid_request`, sans Revoke ni Set-Cookie |
| Erreur technique de révocation | 500 `internal_error` générique, sans Set-Cookie |

Les succès supposent l'absence d'erreur technique. Conserver le cookie lors
d'une telle erreur permet de réessayer : le serveur n'annonce pas une révocation
dont il ne peut confirmer le succès.

La déconnexion est idempotente : la répéter ne réactive pas la session et ne
remplace pas la première date de révocation. Les méthodes GET, HEAD, PUT et DELETE
sur cette route reçoivent 405 avec `Allow: POST`, avant l'appel du handler.

## Pourquoi supprimer le cookie ne suffit pas

Supprimer le cookie retire la référence conservée par ce navigateur, mais ne
change pas la session dans PostgreSQL. Une copie de l'ancien token pourrait
encore être envoyée manuellement à l'API si la session restait valide.

Renseigner `revoked_at` permet à la validation serveur de refuser cette copie.
Après un Logout réussi ayant révoqué la session, réutiliser son ancien token sur
`GET /auth/me` retourne donc 401 Unauthorized. La suppression du cookie et la
révocation PostgreSQL remplissent deux rôles complémentaires.

## Limite connue

La protection CSRF complète des opérations modifiant l'état n'est pas encore
implémentée. `POST /auth/logout` modifie bien un état serveur.

`SameSite=Lax` réduit certains scénarios intersites, mais ne constitue pas la
protection CSRF définitive de FoodShop. La génération d'un secret CSRF lors de la
création de session ne remplace pas un contrôle CSRF des requêtes.

## Repères dans le code

Les chemins ci-dessous sont relatifs à la racine du dépôt.

| Fichier | Responsabilité |
|---|---|
| `api/internal/http/router.go` | Routes publiques et protection de Me |
| `api/internal/auth/handler.go` | Login, contrat SessionManager et configuration du cookie |
| `api/internal/auth/service.go` | Authentification et compte actif |
| `api/internal/auth/password.go` | Hachage et vérification Argon2id |
| `api/internal/users/repository.go` | Recherche utilisateur par email |
| `api/internal/sessions/service.go` | Création, validation et révocation des sessions |
| `api/internal/sessions/repository.go` | Lecture, insertion et mises à jour PostgreSQL |
| `api/internal/auth/middleware.go` | Validation avant accès et identité dans le contexte |
| `api/internal/auth/me.go` | Réponse contenant l'identité courante |
| `api/internal/auth/logout.go` | Révocation puis suppression du cookie |
