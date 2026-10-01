# Nginx de production FoodShop

La production réelle utilise Nginx 1.26.3. Le fichier
[`foodshop.conf`](foodshop.conf) est la configuration candidate préparée pour
SEO-01F-B3 ; il n'est pas installé automatiquement. Le `deploy/Caddyfile`
historique reste une référence distincte et ne décrit pas le proxy actif du
VPS.

## Artefact frontend

`client/dist/foodshop-client/browser` doit être copié sans modification dans
une release immuable :

```text
/srv/foodshop/client/releases/<release-id>/browser
```

Le lien suivant est le document root Nginx :

```text
/srv/foodshop/client/current -> releases/<release-id>/browser
```

La release doit contenir les huit HTML prerendered, `index.csr.html`,
`404.html`, `robots.txt`, `sitemap.xml`, les bundles et les assets. Elle ne
dépend d'aucun `index.html` racine.

## Validation candidate

Les tests sans réseau sont exécutables depuis la racine du dépôt :

```sh
python3 -m unittest deploy/nginx/nginx_config_test.py
bash scripts/tests/smoke-foodshop-http-test.sh
```

Nginx n'est pas installé par le projet. Sur le VPS, B3 devra sauvegarder le
site actif, préparer le candidat sans remplacer le fichier actif, puis lancer :

```sh
sudo nginx -t
```

Le test doit utiliser les chemins Let's Encrypt déjà présents dans le fichier
actif. Aucun reload ne doit être tenté si `nginx -t` échoue.
Les tests structurels ne remplacent pas ce contrôle : une expression régulière
plausible peut encore être rejetée par le parseur de la version Nginx déployée.

Le smoke test accepte l'origine canonique et, facultativement, une IP avant
bascule DNS :

```sh
BASE_URL=https://zozan-shop.ch \
SMOKE_RESOLVE_IP=179.237.106.135 \
bash scripts/smoke-foodshop-http.sh
```

`SMOKE_RESOLVE_IP` produit les options `curl --resolve` pour les variantes
domaine nu et `www`, sur les ports 80 et 443. Le certificat doit rester valide
pour ces noms.

## Bascule coordonnée SEO-01F-B3

Cette release ne peut pas être traitée comme un simple remplacement frontend.
L'ordre de préparation est :

1. vérifier l'identité Git et prendre une sauvegarde complète testée ;
2. sauvegarder le site Nginx actif et noter les symlinks frontend/backend ;
3. préparer les migrations `077` puis `078` et le nouveau binaire Go dans une
   release backend immuable ;
4. préparer la release frontend et vérifier checksums, permissions, huit pages,
   CSR, 404, robots et sitemap ;
5. vérifier que le nouveau backend fournit la taxonomie multilingue et
   `GET /contact/captcha` avant d'exposer le nouveau frontend ;
6. préparer le site Nginx candidat et exécuter `nginx -t` ;
7. pendant la fenêtre contrôlée, appliquer 077 puis 078, basculer le backend,
   le frontend et la configuration Nginx de façon coordonnée ;
8. recharger Nginx une seule fois après validation de la syntaxe ;
9. exécuter le smoke test complet et la revue navigateur ;
10. conserver toutes les versions précédentes jusqu'à validation finale.

Le frontend CONTACT-SEC exige le CAPTCHA et le nouveau backend impose le
CAPTCHA sur `POST /contact`. Déployer l'un sans l'autre casserait le formulaire.

## Rollback

- **Frontend** : repointer atomiquement `current` vers la release précédente.
- **Nginx** : restaurer la sauvegarde du site précédent, exécuter `nginx -t`,
  puis recharger seulement si le test passe.
- **Backend** : repointer `/opt/foodshop/current` vers le binaire précédent et
  redémarrer le service uniquement après avoir prouvé sa compatibilité avec les
  migrations additives 077/078.
- **Base** : ne jamais modifier manuellement `schema_migrations` et ne pas
  tenter de supprimer 077/078 pendant un rollback applicatif.

La compatibilité du backend précédent avec le schéma 077/078 reste une gate
humaine obligatoire avant B3. Si elle n'est pas démontrée, le rollback doit
restaurer l'ensemble depuis la sauvegarde selon une procédure dédiée.

Les endpoints `/health`, `/ready` et `/metrics/runtime` restent publics dans ce
lot, comme dans la configuration auditée. Leur restriction appartient à un
chantier séparé.

## Headers SEC-HTTP-01B

La configuration versionnée ajoute `nosniff`, une politique de référent,
une politique de permissions et `X-Frame-Options` sur toutes les réponses.
HSTS est limité aux serveurs HTTPS, avec une durée initiale de sept jours et
sans `includeSubDomains` ni `preload`. Aucune CSP d'enforcement n'est configurée.

Nginx 1.26.3 n'hérite pas des `add_header` du serveur lorsqu'une `location`
déclare déjà un header de cache ou d'indexation. Les locations concernées
répètent donc explicitement les headers de sécurité ; les tests structurels
contrôlent ce contrat. Le vrai `nginx -t` sur la version de production reste
obligatoire avant toute activation.

## CSP SEC-HTTP-01C-A

La candidate ajoute une politique `Content-Security-Policy-Report-Only`
uniquement aux documents HTML servis par Nginx : pages publiques prerendered,
shell CSR Auth/Shop/Admin et page 404. Les redirections, API, réponses
opérationnelles, CAPTCHA, assets, `robots.txt` et `sitemap.xml` n'envoient pas
ce header, car ils ne créent pas de contexte de navigation HTML.

Le mode Report-Only ne bloque encore aucune ressource. Aucun endpoint de
reporting n'est configuré : les violations doivent être observées dans la
console du navigateur et dans les parcours de test. La politique conserve
volontairement `script-src-attr 'none'`, `style-src 'self'` et
`style-src-attr 'none'` afin de mesurer les scripts, handlers et styles inline
réellement produits par Angular, Material/CDK et le prerender. Il ne faut pas
ajouter automatiquement `unsafe-inline`, `unsafe-eval`, un wildcard ou une
origine inconnue pour faire disparaître un rapport.

L'inventaire déterministe des scripts, styles et attributs inline du build est
produit avec :

```sh
cd client
npm run audit:csp-inline
```

Avant une future CSP appliquée, chaque violation doit être rattachée à une
source connue et les parcours publics, Auth, Shop et Admin doivent être revus,
y compris :

- les Home et Contact FR/DE/IT/EN ;
- Login, Forgot Password, Set Password et Reset Password ;
- Catalogue, panier, confirmation Checkout, Orders, Invoice et Profile ;
- Home, Users, Products, Orders, Claims, Promotions et imports/exports Admin ;
- menus, overlays et dialogs Material/CDK, drawer, renouvellement CAPTCHA,
  formulaires, images, PDF, exports Blob et vue mobile 320 px.

Les violations attendues concernent les JSON-LD, le contrat Angular event
replay/jsaction, `ng-state`, les styles critiques et composants intégrés au
HTML, le handler `onload="this.media='all'"` des fontes optimisées et les styles
runtime de Material/CDK. Une origine externe inattendue reste suspecte. Les
hashes inventoriés ne sont volontairement pas ajoutés à la politique 01C-A.
`connect-src 'self'` doit suffire aux flux Auth, CAPTCHA, Contact, Catalogue,
Cart, Checkout, Orders, Invoice, Profile et Admin. `img-src 'self' data:` couvre
les images et logos servis par FoodShop ainsi que la Data URL CAPTCHA ; `blob:`
n'est pas autorisé sans violation runtime démontrant un besoin précis.

L'enforcement ne pourra être étudié qu'après un parcours complet sans origine
inconnue, une décision explicite sur les scripts et styles inline, et une
validation des comportements Angular d'hydratation et de Material/CDK.
L'auto-hébergement des polices reste une amélioration possible ; la candidate
autorise provisoirement `https://fonts.gstatic.com` pour les polices seulement.

Le rollback de 01C consiste à retirer les huit directives Report-Only des
locations HTML. Il ne doit supprimer ni HSTS, ni `nosniff`, ni la politique de
référent, ni la politique de permissions, ni `X-Frame-Options`.

## CSP enforcement par release immuable

Le build production désactive uniquement l'inlining des styles critiques afin
que les handlers `onload` générés pour leur chargement ne soient pas nécessaires.
Après le prerender et la génération SEO, `generate-csp.mjs` analyse exclusivement
`client/dist/foodshop-client/browser`. Il refuse tout script exécutable inconnu,
handler HTML ou attribut `style`, puis écrit dans `dist/foodshop-client/csp` :

- `csp-manifest.json`, avec l'inventaire et l'empreinte des HTML ainsi que les
  hashes des scripts Angular exécutables ;
- `csp-enforcement.conf`, l'unique directive `add_header` à inclure dans les
  locations qui servent des documents HTML.

`style-src-elem 'self' 'unsafe-inline'` autorise les éléments `<style>` créés par
Angular Material/CDK. Cette exception ne s'applique ni aux scripts, protégés par
des hashes, ni aux attributs HTML, maintenus à `style-src-attr 'none'`.

Une release à activer doit contenir côte à côte `browser/` et `csp/`. Les deux
configurations Nginx liées à son SHA complet se génèrent sans modifier la
candidate Report-Only du dépôt :

```sh
python3 deploy/nginx/render_release_config.py \
  --release-id <sha-git-complet> \
  --release-dir /srv/foodshop/client/releases/<sha-git-complet> \
  --output-dir /tmp/foodshop-nginx-release
```

Le renderer revalide l'empreinte de chaque HTML et la politique avant de créer
une variante enforcement et une variante Report-Only. Chacune référence
explicitement `/srv/foodshop/client/releases/<sha>/browser`; la variante
enforcement inclut le fichier CSP du même SHA. L'activation remplace le site
Nginx complet puis exécute `nginx -t` avant un unique reload. Les anciens workers
conservent ainsi l'ancien root et l'ancienne CSP, tandis que les nouveaux workers
reçoivent ensemble le nouveau root et les nouveaux hashes.

Le rollback CSP rapide utilise la variante Report-Only générée pour le même SHA :
le frontend ne change pas, les headers 01B restent identiques et seul
l'enforcement disparaît. Aucun fichier `current` n'intervient dans cette paire.
Le vrai `nginx -t` et des parcours Chrome, Safari et Firefox restent obligatoires
avant la production. Le header Report-Only parallèle n'est pas conservé avec
l'enforcement : il doublerait le bruit sans tester une politique différente.
