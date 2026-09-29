# PROD-01 — Architecture d'hébergement

## Flux public

```text
Navigateur
  │ HTTPS 443
  ▼
Caddy
  ├── fichiers Angular construits
  └── proxy same-origin vers 127.0.0.1:8080
        └── API Go
             ├── PostgreSQL privé
             ├── STORAGE_ROOT persistant
             └── SMTP sortant
```

Caddy constitue la seule frontière HTTP publique. Il termine TLS, sert le build Angular et
transmet les routes API vers le listener Go en loopback. Le navigateur conserve ainsi une
origine unique pour l'interface, les cookies de session et les appels API.

## Réseau et ports

| Composant | Exposition attendue |
|---|---|
| Caddy | TCP 80/443 publics, 80 servant la redirection et le challenge éventuel |
| API Go | `127.0.0.1:8080`, jamais directement publique |
| PostgreSQL | réseau privé ou loopback, jamais Internet |
| SMTP | connexion sortante TLS authentifiée |
| SSH | source et politique à décider avant le déploiement |

`HTTP_ADDR` doit rester loopback en production. `TRUSTED_PROXY_CIDRS` doit désigner uniquement
le pair Caddy réellement autorisé à fournir l'adresse cliente relayée.

## Cookies et CSRF

- `COOKIE_SECURE=true` en production.
- Angular et l'API partagent la même origine.
- Les mutations authentifiées restent protégées par le mécanisme CSRF FoodShop.
- Caddy ne doit ni fabriquer ni journaliser des cookies ou tokens applicatifs.

## Diagnostics

`health`, `ready`, métriques JSON et pprof partagent actuellement le ServeMux de l'API. Leur
confidentialité dépend du bind loopback et du filtrage Caddy. Aucune route de diagnostic ne doit
être publiée par défaut.

## Persistance

Composants persistants :

- PostgreSQL ;
- `STORAGE_ROOT`, qui contient notamment images, PDF et logos ;
- sauvegardes validées et leurs manifests ;
- configuration et secrets hors Git.

Composants remplaçables :

- binaire Go ;
- build Angular ;
- configuration Caddy versionnée sans secret ;
- unités de service et scripts de déploiement.

La base et le stockage doivent être sauvegardés comme un ensemble cohérent. Un nouveau release
ne doit jamais écrire ses assets métier dans son propre répertoire de code.

## Cible Linux stabilisée

La cible recommandée est Debian 13 stable `amd64`. Le processus Go utilise le compte système
non interactif `foodshop:foodshop`, écoute sur loopback et écrit uniquement dans
`/var/lib/foodshop/storage`. Les releases backend root-owned résident sous `/opt/foodshop`, le
frontend lu par Caddy sous `/srv/foodshop/client`, et la configuration root-owned sous
`/etc/foodshop`.

Le layout, les permissions, l'unité systemd et la procédure de maintenance sont définis dans
[PROD-02](PROD-02-serveur-linux-systemd.md). Ces artefacts sont versionnés mais n'ont pas encore
été installés ni validés sur un VPS réel.

## Décisions encore ouvertes

- fournisseur, taille du VPS et cadence de mises à jour ;
- politique SSH, clés et accès de secours ;
- règles finales du pare-feu ;
- validation réelle du hardening systemd ;
- supervision externe et destination des sauvegardes hors machine.
