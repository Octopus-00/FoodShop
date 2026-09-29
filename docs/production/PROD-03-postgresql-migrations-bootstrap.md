# PROD-03 — PostgreSQL, migrations et premier Admin

## Ordre obligatoire

Depuis le répertoire `api`, avec la configuration de production chargeable :

```text
migration-check
→ bootstrap-admin
→ server
```

Malgré son nom, `migration-check` applique les migrations manquantes. `bootstrap-admin` n'applique
aucun SQL de migration : il compare en lecture seule l'ensemble des fichiers `migrations/*.sql`
avec toutes les versions présentes dans `schema_migrations`. Une table absente, une version
manquante ou une version inattendue provoque un refus.

## Prérequis

- `FOODSHOP_ENV=production` ;
- variables fournies par l'environnement du processus ou par un `.env` optionnel ;
- PostgreSQL joignable avec un schéma exactement à jour ;
- SMTP de production avec TLS et authentification ;
- `APP_PUBLIC_URL` public en HTTPS ;
- aucun Admin existant pour `create`.

L'absence de `.env` est acceptée. S'il existe, le fichier ne fournit que les valeurs absentes :
les variables déjà présentes dans le processus restent prioritaires. Toute autre erreur de lecture
ou de syntaxe arrête la commande. En production, systemd fournit les variables par
`EnvironmentFile=/etc/foodshop/foodshop.env`.

## Création initiale

```bash
bootstrap-admin create \
  --email admin@example.invalid \
  --first-name Prenom \
  --last-name Nom
```

Remplacer les valeurs factices. Ne jamais ajouter de mot de passe à la commande.

La transaction prend le verrou advisory réservé `49002004`, refuse tout Admin existant, puis crée :

- un `User` actif, `ADMIN`, `INDIVIDUAL` ;
- aucun `password_hash` ni `password_set_at` ;
- une invitation de 48 heures dont seul le SHA-256 est persisté ;
- `USER_CREATED` et `PASSWORD_INVITATION_CREATED` avec acteur `NULL`.

Le commit précède SMTP. Le lien et le secret ne sont jamais affichés.

## Récupération stricte

Renvoi après panne SMTP, expiration, révocation ou invitation absente :

```bash
bootstrap-admin recover \
  --admin-id 123 \
  --expected-email admin@example.invalid
```

Correction de l'adresse avant définition du mot de passe :

```bash
bootstrap-admin recover \
  --admin-id 123 \
  --expected-email ancienne@example.invalid \
  --new-email nouvelle@example.invalid
```

La récupération exige exactement un Admin, avec le même ID et le même e-mail canonique, actif et
sans mot de passe. Plusieurs Admins, un compte inactif ou un mot de passe présent provoquent un
refus sans mutation. Une correction d'e-mail conserve le User ID, révoque tous les tokens ouverts
et lie la nouvelle invitation à la nouvelle adresse.

## Échec SMTP

Après un commit réussi :

- le User et une éventuelle correction d'e-mail restent persistés ;
- le token nouvellement émis est révoqué ;
- la commande retourne un code non nul ;
- une nouvelle exécution `recover` utilise l'e-mail désormais courant.

Si la révocation compensatoire échoue, arrêter l'exploitation et examiner l'état en base avant
toute autre tentative. Aucun token ou lien ne doit être copié depuis les logs.

## Codes de sortie

| Code | Sens |
|---:|---|
| 0 | invitation envoyée, opération complète |
| 2 | arguments ou configuration invalides |
| 3 | état métier refusé ou e-mail déjà utilisé |
| 4 | schéma, connexion ou transaction PostgreSQL en échec |
| 5 | livraison SMTP ou compensation après commit en échec |

## Vérifications

- Confirmer l'ID et l'e-mail annoncés, jamais un token.
- Confirmer la réception de l'invitation par le destinataire attendu.
- Définir le mot de passe via le lien reçu.
- Vérifier la connexion Admin.
- Vérifier qu'une nouvelle commande `recover` est ensuite refusée.
- Conserver les journaux d'exploitation selon la politique de rétention.

Ne jamais utiliser `dev-seed-users`, `dev-seed-catalog` ou `dev-seed-catalog-volume` contre la
production. Ne jamais improviser un `INSERT` ou `UPDATE` SQL pour contourner un refus du bootstrap.
