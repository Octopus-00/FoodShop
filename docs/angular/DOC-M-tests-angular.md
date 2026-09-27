# DOC-M — Comprendre et tester une application Angular

## Objectif

Ce chapitre explique les tests Angular réellement présents dans FoodShop. Il ne cherche pas à
présenter tout Jasmine ou tout Karma. Il montre comment partir d'un fichier de production,
retrouver son fichier `*.spec.ts`, préparer une situation, déclencher une action et vérifier le
résultat.

```text
code de production
  ↓
fichier .spec.ts
  ↓
préparation du test
  ↓
action
  ↓
observation
  ↓
expect(...)
  ↓
PASS ou FAIL
```

Les liens de ce chapitre pointent vers les tests présents à la baseline
`2f5ddbb663b2acf67a5dc4c29d4583dcf1c7922f`.

## 1. La réalité de la suite FoodShop

À cette baseline, Git suit **134 fichiers `*.spec.ts`** dans `client/`. Parmi eux, **132** se
trouvent sous `client/src/app`. Les deux autres vérifient l'asset de la mascotte et le proxy de
développement :

- [`client/src/mascot-asset.spec.ts`](../../client/src/mascot-asset.spec.ts) ;
- [`client/src/proxy-config.spec.ts`](../../client/src/proxy-config.spec.ts).

La répartition suivante est une classification pédagogique exclusive : chaque fichier est compté
une seule fois, d'après la responsabilité principale de ce qu'il teste.

| Famille | Fichiers | Exemples |
|---|---:|---|
| Composants et pages | 53 | Contact, Catalogue, Claim Detail, QuantityInput |
| Services et orchestration | 35 | services HTTP, coordinators, contextes Shop |
| Mappers | 14 | DTO Catalogue, Orders, Claims, Users |
| Helpers et formatters | 9 | quantités, dates civiles, audiences |
| Guards | 8 | `adminGuard`, `shopGuard`, guards client |
| État et domaine | 5 | `CartState`, `CatalogState`, quantités et monnaie |
| Routing | 5 | routes racine, Admin, Public, Profile, Client Orders |
| Infrastructure et autres | 5 | initialiseur, interceptors, asset, proxy |
| **Total** | **134** | **132 sous `client/src/app` + 2 à la racine de `src`** |

Cette répartition décrit mieux FoodShop qu'une pyramide théorique imposée de l'extérieur. La suite
contient beaucoup de tests de composants/pages et de services, mais aussi des tests très isolés de
fonctions pures et des tests d'intégration Angular autour du routeur, des formulaires ou du DOM.

## 2. Les outils réellement configurés

Le manifeste [`client/package.json`](../../client/package.json), la cible `test` de
[`client/angular.json`](../../client/angular.json) et
[`client/tsconfig.spec.json`](../../client/tsconfig.spec.json) donnent la pile exacte.

| Outil | Rôle | Exemple FoodShop |
|---|---|---|
| Jasmine 5 | écrit les suites, les cas, les assertions et les spies | `describe`, `it`, `expect`, `jasmine.createSpyObj` |
| Karma 6 | lance les tests dans un navigateur et remonte les résultats | builder `@angular/build:karma` |
| Chrome launcher | fournit le navigateur à Karma | exécution locale ou `ChromeHeadless` |
| Angular TestBed | construit un environnement d'injection et de rendu contrôlé | tests de pages, services, guards et state |
| ComponentFixture | relie une instance de composant, son template et le DOM rendu | `QuantityInput`, `ContactPage` |
| HttpTestingController | intercepte les requêtes `HttpClient` sans réseau réel | `ContactApiService`, services Admin |
| `fakeAsync` et `tick` | contrôlent le temps asynchrone virtuel | recherche Stock avec debounce de 250 ms |
| `TestBed.flushEffects()` | exécute les effects Angular en attente dans certains tests | liaison session/panier |
| spies Jasmine | remplacent un collaborateur et mémorisent ses appels | faux service API injecté dans une page |
| RxJS `of`, `Subject`, `throwError` | simulent succès immédiat, requête en cours et erreur | pages Contact, Claims et Catalogue |

`zone.js/testing` est chargé par la cible Angular. Le type global `jasmine` est déclaré dans
`tsconfig.spec.json`. Il n'existe pas de configuration Jest ou Vitest et il ne faut donc pas lire
ces tests avec leurs conventions. Aucun fichier `karma.conf.js` personnalisé ni fichier global de
setup n'est suivi : la configuration vient de la cible Angular CLI.

## 3. Lancer les tests

Depuis `client/`, la commande définie par le projet est :

```bash
npm test
```

Elle exécute le script `ng test`. Le builder Karma reste normalement en observation après une
première exécution. Pour une passe unique, par exemple en CI ou avant une validation :

```bash
npm test -- --no-watch --browsers=ChromeHeadless
```

Angular CLI accepte aussi un fichier ciblé avec l'option de son builder :

```bash
npm test -- --no-watch --browsers=ChromeHeadless \
  --include='src/app/modules/admin/shared/product-quantity-display.spec.ts'
```

La méthode de travail est donc : lancer d'abord le spec concerné pour obtenir une boucle courte,
puis la suite globale pour détecter une régression ailleurs. Le script `watch` de `package.json`
concerne **le build**, pas les tests. Le nombre affiché sous la forme `1232 SUCCESS` est le nombre
de cas exécutés lors d'une passe donnée ; il évolue à mesure que des `it(...)` sont ajoutés ou
retirés et ne constitue pas une constante du projet.

## 4. Le premier test : préparer, agir, vérifier

Le point de départ le plus simple est
[`product-quantity-display.spec.ts`](../../client/src/app/modules/admin/shared/product-quantity-display.spec.ts).
Il teste une fonction pure, sans navigateur rendu, HTTP ou injection.

```ts
describe('formatProductQuantity', () => {
  it('formats discrete units as whole quantities with their appropriate plural', () => {
    expect(formatProductQuantity('10.000', 'PIECE')).toBe('10 PIECES');
  });
});
```

On peut le lire en trois étapes :

1. **Préparer** : les entrées sont `'10.000'` et `'PIECE'`.
2. **Agir** : appeler `formatProductQuantity(...)`.
3. **Vérifier** : le résultat doit être exactement `'10 PIECES'`.

Le même spec verrouille aussi `'1.500' + 'KG' → '1.5 KG'`. Ces tests sont rapides et isolés :
une entrée produit directement une sortie et aucun état extérieur n'intervient.

### `describe`, `it` et `expect`

- `describe('formatProductQuantity', ...)` regroupe les comportements d'un même sujet ;
- `it('formats ...', ...)` décrit un comportement attendu ; lu comme une phrase, « it formats… »
  signifie « la fonction formate… » ;
- `expect(valeurRéelle).toBe(valeurAttendue)` compare le résultat obtenu au résultat attendu.

Les matchers les plus visibles dans FoodShop sont :

| Matcher | Question posée |
|---|---|
| `toBe` | est-ce exactement cette valeur primitive ou cette référence ? |
| `toEqual` | la structure complète est-elle équivalente ? |
| `toContain` | le texte ou la collection contient-il cet élément ? |
| `toBeTrue` / `toBeFalse` | le booléen a-t-il la valeur attendue ? |
| `toBeNull` | l'absence est-elle bien représentée par `null` ? |
| `toHaveBeenCalledWith` | le collaborateur a-t-il reçu ces arguments ? |
| `toHaveBeenCalledOnceWith` | les arguments sont-ils exacts et l'appel unique ? |
| `toHaveBeenCalledTimes` | combien d'appels ont eu lieu ? |
| `toThrowError` | une entrée invalide déclenche-t-elle l'erreur attendue ? |
| `jasmine.objectContaining` | les champs importants sont-ils présents sans comparer tout l'objet ? |

`toBe` et `toEqual` ne sont pas interchangeables : `toBe` convient aux chaînes, nombres,
booléens ou à l'identité d'un objet ; `toEqual` compare récursivement tableaux et objets.

## 5. Préparation commune avec `beforeEach`

[`quantity-input.spec.ts`](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.spec.ts)
prépare avant chaque test le composant standalone et un panier vide :

```ts
beforeEach(async () => {
  await TestBed.configureTestingModule({ imports: [QuantityInput] }).compileComponents();
  cart = TestBed.inject(CartState);
  cart.clear();
});
```

Chaque `it` reçoit ainsi un environnement neuf. Le nettoyage du panier est répété avant chaque cas,
ce qui évite qu'une quantité ajoutée par un test influence le suivant.

`afterEach` sert au nettoyage symétrique. Les specs HTTP appellent souvent `http.verify()`, les
tests avec overlay détruisent leur `OverlayContainer`, le viewer ferme tous les dialogs, et les
tests qui modifient l'historique ou le DOM remettent ces ressources dans leur état initial.

## 6. Tester un mapper et la frontière runtime

[`catalog-api.mapper.spec.ts`](../../client/src/app/modules/shop/data-access/catalog-api.mapper.spec.ts)
teste le passage du JSON backend au modèle utilisé par le Shop.

```text
DTO valide
  → catalogProductPageFromDto
  → modèle CatalogProduct
  → valeurs exactes vérifiées
```

Le test confirme par exemple que `category_id` devient `categoryId`, que les identifiants BIGINT
restent des chaînes et que `has_image` devient `hasImage`. Il vérifie aussi l'immuabilité : le
mapper produit de nouvelles structures sans réutiliser les tableaux reçus.

Le chemin d'erreur est aussi important : des valeurs `has_image` telles que `null`, `0`, `1` ou
`'true'` doivent provoquer un `TypeError`, car le contrat exige un booléen. TypeScript vérifie le
code à la compilation, mais un serveur peut envoyer n'importe quel JSON au runtime. Les tests du
mapper protègent précisément cette frontière.

Un mapper plus complexe, comme
[`client-orders-api.mapper.spec.ts`](../../client/src/app/modules/shop/orders/data-access/client-orders-api.mapper.spec.ts),
se lit couche par couche :

1. enveloppe de pagination ;
2. résumé de commande ;
3. lignes historiques imbriquées ;
4. totaux ;
5. timeline ;
6. cas invalides.

Il vérifie notamment que les snapshots `LEGACY` conservent les anciennes unités et que les
snapshots `PACKAGE_V2` respectent leurs nouvelles contraintes. Le test ne consulte jamais le
produit courant pour réinterpréter une ancienne commande.

## 7. TestBed : une mini-application contrôlée

`TestBed` est l'environnement Angular construit pour un test. Il sait compiler un composant,
résoudre ses dépendances et fournir le routeur ou `HttpClient` sans démarrer toute l'application.

FoodShop utilise des composants standalone. Ils apparaissent donc généralement dans `imports` :

```ts
await TestBed.configureTestingModule({
  imports: [ContactPage],
  providers: [
    provideRouter([]),
    { provide: ContactApiService, useValue: api },
  ],
}).compileComponents();
```

Il n'y a pas de `declarations` à ajouter pour ce composant standalone. `providers` remplace ici le
vrai service Contact par un double de test. `TestBed.inject(ContactApiService)` récupère un service
de la même manière que l'injection Angular de production, mais depuis l'injecteur du test.

## 8. Tester un service HTTP sans appeler le backend

[`contact-api.service.spec.ts`](../../client/src/app/modules/public/data-access/contact-api.service.spec.ts)
montre le flux complet :

```text
test
  ↓
ContactApiService
  ↓
HttpClient
  ↓
HttpTestingController intercepte POST /contact
  ↑
req.flush(fausse réponse 202)
  ↑
l'Observable émet vers le test
```

La configuration utilise les providers réels d'Angular :

```ts
providers: [provideHttpClient(), provideHttpClientTesting()]
```

`provideHttpClientTesting()` remplace le transport réseau. Aucun appel à `localhost:8080` n'a
lieu. Après `sendContact(request).subscribe(...)`, le test récupère la requête :

```ts
const pending = http.expectOne('/contact');
expect(pending.request.method).toBe('POST');
expect(pending.request.body).toEqual(request);
pending.flush(
  { message: 'Votre message a bien été envoyé.' },
  { status: 202, statusText: 'Accepted' },
);
```

Vérifier seulement l'URL serait insuffisant : une régression de `POST` vers `GET`, un body modifié
ou un header absent pourrait passer. Les services Checkout et Product Import vérifient ainsi aussi
le header `Idempotency-Key`.

Les erreurs se simulent avec le second argument de `flush` :

```ts
request.flush({}, { status: 500, statusText: 'Error' });
```

Le test observe ensuite l'erreur émise ou l'état d'erreur affiché par la page. Enfin,
`http.verify()` garantit qu'aucune requête inattendue n'est restée en attente. Plusieurs specs le
font dans `afterEach`, ce qui protège tous leurs cas, même ceux qui échouent avant la fin normale.

## 9. Spies, mocks et fixtures

Un spy est un faux collaborateur qui mémorise ses appels. Dans
[`contact.spec.ts`](../../client/src/app/modules/public/pages/contact/contact.spec.ts) :

```ts
api = jasmine.createSpyObj<ContactApiService>('ContactApiService', ['sendContact']);
```

Le test choisit ensuite sa réponse avec `and.returnValue(of(...))` ou un `Subject`, déclenche
`page.submit()`, puis vérifie `toHaveBeenCalledOnceWith(...)`. `spyOn(objet, 'méthode')` est utilisé
quand un objet réel doit rester en place tout en enregistrant un appel. `jasmine.createSpy('close')`
crée une fonction isolée, par exemple pour le bouton de fermeture du viewer.

| Concept | But | Exemple FoodShop |
|---|---|---|
| Mock/double | remplacer une dépendance entière avec un comportement contrôlé | `CatalogApiDouble`, faux `ContactApiService` |
| Spy | mémoriser les appels et éventuellement remplacer le résultat | `spyOn(router, 'navigate')` |
| Fixture de données | construire un DTO ou modèle représentatif | fonctions `productDto()`, `detail()`, `page()` |
| `ComponentFixture` | piloter une instance Angular et son DOM | fixture de `QuantityInput` |

Le mot *fixture* est ambigu : une fixture de données est un simple objet de test ; une
`ComponentFixture<T>` est un outil Angular contenant le composant, son rendu et les commandes de
test.

Les helpers `product()`, `detail()`, `page()`, `productDto()`, `createdUser()` ou `createComponent()`
évitent de recopier des objets de 20 à 40 champs. Ils placent les valeurs par défaut au même endroit,
puis un test surcharge uniquement le champ pertinent. Ils restent locaux à leurs specs ; FoodShop
n'a pas une grande bibliothèque globale de fixtures qui cacherait le scénario.

## 10. Tester un composant et son DOM

Le cycle courant est :

```text
TestBed.configureTestingModule
  → TestBed.createComponent
  → ComponentFixture
  → fixture.componentInstance
  → fixture.detectChanges()
  → fixture.nativeElement
```

`componentInstance` donne accès à la classe TypeScript. `nativeElement` donne accès au DOM rendu.
`detectChanges()` demande à Angular de propager l'état courant vers le template. Il faut l'appeler
après une modification qui doit apparaître à l'écran ; une fonction pure ou une assertion directe
sur un signal n'en a pas nécessairement besoin.

Dans `QuantityInput`, le helper utilise l'API d'input réellement retenue par FoodShop :

```ts
fixture.componentRef.setInput('target', target);
fixture.componentRef.setInput('quantity', '4');
fixture.detectChanges();
```

Puis le test inspecte l'`input` natif, son `value`, `inputmode`, `min`, `aria-invalid` ou son message
d'erreur. Il vérifie ainsi le comportement visible, pas seulement une propriété interne.

### Input, output et événement utilisateur

Le même spec couvre les trois mécanismes :

1. `componentRef.setInput(...)` fournit les inputs ;
2. `quantityChange.subscribe(...)` observe l'output ;
3. le test change `input.value`, envoie `new Event('input')`, puis appelle `detectChanges()`.

Pour une action plus simple, un test récupère un bouton et appelle `button.click()`. Le viewer
d'image vérifie ainsi que le bouton visible appelle une fois `DialogRef.close`.

## 11. Reactive Forms et validateurs

[`contact.spec.ts`](../../client/src/app/modules/public/pages/contact/contact.spec.ts) part d'un
formulaire invalide, remplit les contrôles, soumet, puis vérifie le payload exact transmis au
service. D'autres pages utilisent `setValue` lorsque chaque champ doit être fourni et `patchValue`
pour une modification partielle.

Les tests séparent plusieurs responsabilités :

- champs `required` et format email ;
- limites Unicode mesurées comme le fait le validateur ;
- consentement obligatoire ;
- focus du premier champ invalide ;
- blocage d'un double envoi pendant qu'un `Subject` reste en attente ;
- succès, reset du formulaire et message accessible ;
- erreur HTTP et possibilité de réessayer.

Une validation frontend aide l'utilisateur et protège l'état de la page. Elle ne remplace jamais
la validation backend : le navigateur peut être contourné et les deux niveaux sont testés dans
leurs suites respectives.

## 12. Signals, `computed` et effects

Les tests de [`cart-state.spec.ts`](../../client/src/app/modules/shop/state/cart-state.spec.ts)
lisent directement des signals :

```text
expect(cart.isEmpty()).toBeTrue()
cart.setQuantity(product, '3')
expect(cart.isEmpty()).toBeFalse()
expect(cart.totalGrossCents()).toBe(...)
```

Lorsqu'un signal source change, les `computed` comme `isEmpty`, une quantité totale ou un total
monétaire sont relus et doivent refléter le nouvel état. Il n'est pas nécessaire d'appeler
`detectChanges()` si le test ne rend pas de template.

Les effects ont une autre temporalité. Dans
[`shop-session-coordinator.spec.ts`](../../client/src/app/modules/shop/shell/shop-session-coordinator.spec.ts),
une modification de session doit attacher ou détacher le panier. Le test procède ainsi :

```ts
session.setAuthenticated(identity('42'));
TestBed.flushEffects();
expect(attachUser).toHaveBeenCalledOnceWith('42');
```

`flushEffects()` demande à l'environnement de test d'exécuter les effects Angular encore en
attente. Sans cela, l'assertion pourrait se produire avant l'effet. Cette règle ne concerne pas
tous les signals : une lecture directe ou un `computed` synchrone n'exige pas automatiquement un
flush.

À cette baseline, `TestBed.flushEffects()` apparaît dans sept suites Shop, notamment Catalogue,
Cart, Profile et les coordinators du shell.

## 13. Temps virtuel, `fakeAsync` et debounce

[`admin-stock.spec.ts`](../../client/src/app/modules/admin/pages/stock/admin-stock.spec.ts) teste une
recherche retardée de 250 ms :

```ts
it('synchronizes ... debounced search filters', fakeAsync(() => {
  page.search.setValue('huile');
  tick(249);
  expect(navigate).not.toHaveBeenCalled();
  tick(1);
  expect(navigate).toHaveBeenCalled();
}));
```

`fakeAsync` place le cas dans une zone où le temps est contrôlé. `tick(249)` avance l'horloge
virtuelle sans attendre réellement, puis `tick(1)` franchit exactement la limite. FoodShop utilise
`fakeAsync` et `tick`, mais pas la fonction Angular `flush()` dans ses specs à cette baseline ; il
ne faut pas confondre cette dernière avec `request.flush(...)` du faux backend HTTP.

[`catalog-state.spec.ts`](../../client/src/app/modules/shop/state/catalog-state.spec.ts) couvre aussi
le debounce et un changement de session pendant l'attente. Le résultat ancien ne doit pas contaminer
le nouveau contexte.

## 14. Guards et `UrlTree`

[`admin.guard.spec.ts`](../../client/src/app/core/guards/admin.guard.spec.ts) prépare `SessionState`,
puis appelle le guard fonctionnel dans le contexte d'injection :

```ts
const result = TestBed.runInInjectionContext(() => adminGuard(route, state));
```

Un Admin reçoit `true`. Un visiteur anonyme ou un utilisateur sans droit reçoit un `UrlTree`.
Le test le transforme en URL avec `router.serializeUrl(...)` et vérifie `/login`, `/shop` ou
`/shop/orders`.

Un guard ne renvoie donc pas seulement oui ou non. Un `UrlTree` décrit une redirection que le
routeur exécutera sans navigation impérative dans le guard. Cette relation complète les explications
de DOC-C et DOC-D.

## 15. Routing et paramètres de route

[`admin.routes.spec.ts`](../../client/src/app/modules/admin/admin.routes.spec.ts) inspecte la
configuration réelle. Il vérifie les composants associés et l'ordre des routes statiques avant les
segments dynamiques : `products/import` doit précéder `products/:id/edit`, par exemple.

Les autres specs de routing contrôlent les guards, lazy loads, routes parentes et wildcards. Elles
ne démarrent pas un navigateur complet ; elles valident la structure qu'Angular consommera.

Pour une page de détail, le test fournit directement `ActivatedRoute`. Dans
[`admin-claim-detail.spec.ts`](../../client/src/app/modules/admin/pages/claim-detail/admin-claim-detail.spec.ts) :

```ts
{ provide: ActivatedRoute,
  useValue: { snapshot: { paramMap: { get: () => '10' } } } }
```

La page lit ainsi `:id` comme en production, sans saisir une URL dans un navigateur réel.

## 16. Panier, persistance et concurrence logique

Les tests de `CartState` couvrent les quantités, la suppression à zéro, les totaux, la liaison à un
utilisateur ou une Company et la persistance. Le test plus bas niveau
[`cart-storage.spec.ts`](../../client/src/app/modules/shop/data-access/cart-storage.spec.ts) injecte
un `MemoryStorage` au lieu du `localStorage` du navigateur. Il vérifie :

- les clés versionnées avec identifiants exacts ;
- l'isolation des paniers Employee par Company ;
- la suppression d'un panier vide ;
- le rejet atomique d'un JSON invalide ou ancien ;
- la suppression d'une donnée corrompue ;
- le comportement sûr lorsque le storage lance une exception.

Le double est recréé dans `beforeEach`, donc aucune clé ne fuit vers le test suivant.

La « concurrence » frontend est souvent un ordre de réponses asynchrones. Dans
`catalog-state.spec.ts`, la requête A part dans un ancien contexte, la requête B part dans le
nouveau, B répond puis A répond tardivement. Le state doit conserver B et ignorer A. Ce test protège
contre un écran qui reviendrait silencieusement à des produits obsolètes.

## 17. Idempotence et double action

Deux notions proches sont distinguées :

- `checkout-api.service.spec.ts` et `admin-products-api.service.spec.ts` vérifient le transport exact
  de la clé `Idempotency-Key` attendue par l'API ;
- `contact.spec.ts` et plusieurs formulaires vérifient qu'un deuxième clic pendant une requête en
  cours ne déclenche pas un second appel.

Le premier cas teste le contrat HTTP frontend. Il ne prétend pas prouver à lui seul l'idempotence
transactionnelle du backend. Le second protège l'interface contre une double action immédiate.

## 18. Snapshots historiques et formatters intégrés

Le mapper Client Orders vérifie que `product_name`, `product_unit`, `quantity` et le modèle de prix
proviennent du snapshot de ligne. Claim Detail vérifie ensuite leur présentation dans une vraie
page.

Cette différence est importante :

- [`product-quantity-display.spec.ts`](../../client/src/app/modules/admin/shared/product-quantity-display.spec.ts)
  teste directement la fonction `formatProductQuantity` ;
- [`admin-claim-detail.spec.ts`](../../client/src/app/modules/admin/pages/claim-detail/admin-claim-detail.spec.ts)
  vérifie que la page l'utilise aux bons endroits.

Le second confirme dans le DOM `5 PIECES`, `10 PIECES` et `1.5 KG` pour la quantité réclamée, la
quantité commandée historique et le remplacement. Il protège le raccord entre le helper et le
template, tandis que le premier protège les règles de formatage elles-mêmes.

## 19. Tester les erreurs

Une suite utile ne couvre pas seulement le chemin heureux. FoodShop teste plusieurs familles :

| Erreur | Exemple | Observation |
|---|---|---|
| HTTP | Stock, Contact, Claims | message neutre, état d'erreur, retry |
| DTO invalide | mappers Catalogue, Orders, Claims | `TypeError`, aucun modèle incohérent |
| Formulaire invalide | Contact, créations Admin | aucun appel API, message et focus |
| Ressource absente | pages de détail | état not found contrôlé |
| Conflit métier | Order Detail, Claim Detail | erreur affichée, données rechargées si prévu |
| Réponse tardive | `CatalogState` | réponse obsolète ignorée |
| Storage corrompu | `CartStorage` | suppression et panier vide |

Tester seulement le succès laisserait sans protection les branches qui doivent justement éviter
une mauvaise mutation, une fuite d'information ou un écran bloqué.

## 20. Accessibilité, clavier et dialogs

Les tests DOM inspectent des comportements d'accessibilité concrets : labels associés, `aria-label`,
`aria-invalid`, `aria-describedby`, rôles `alert` et `status`, focus initial et retour du focus.

[`product-image-viewer.spec.ts`](../../client/src/app/modules/shop/pages/catalog/product-image-viewer/product-image-viewer.spec.ts)
teste un dialog CDK complet :

1. clic sur le déclencheur ;
2. focus initial sur Fermer ;
3. présence du focus trap ;
4. blocage du scroll global ;
5. clic dans le panneau sans fermeture ;
6. fermeture par `Escape` ou backdrop ;
7. retour du focus au déclencheur ;
8. nettoyage de l'overlay dans `afterEach`.

Les pages Admin Stock, Company et Orders vérifient aussi les confirmations clavier, le premier champ
invalide et la restauration du focus. Ces assertions complètent la validation visuelle : une modale
peut sembler correcte à la souris tout en restant inutilisable au clavier.

## 21. Isoler les tests

Un test doit pouvoir s'exécuter seul, après n'importe quel autre test et dans un ordre différent.
Les principaux risques observés dans FoodShop sont :

- clés persistées dans un storage ;
- spies dont les compteurs n'ont pas été remis à zéro ;
- timers ou debounce encore en attente ;
- effects non exécutés ;
- requêtes HTTP non consommées ;
- overlays ou éléments ajoutés à `document` ;
- TestBed configuré différemment par plusieurs scénarios.

Les réponses concrètes sont `beforeEach`, `afterEach`, `http.verify()`, `closeAll()`, destruction de
l'overlay, suppression des éléments DOM, nouveaux doubles de storage, `calls.reset()` et parfois
`TestBed.resetTestingModule()`.

## 22. Les types de tests rencontrés

| Type | Ce qu'il teste | Dépendances | Vitesse relative | Exemple |
|---|---|---|---|---|
| Fonction pure | entrée → sortie | aucune Angular | très courte | formatter de quantité |
| Domaine/state | règles et signals | TestBed parfois | courte | `CartState` |
| Mapper | contrat DTO runtime | objets de données | courte | Catalogue mapper |
| Service HTTP | URL, méthode, body, mapping | faux `HttpClient` | courte | Contact API |
| Guard | décision et redirection | SessionState, Router | courte | `adminGuard` |
| Routing | configuration des routes | tableau de routes | courte | `ADMIN_ROUTES` |
| Composant | classe + injections | TestBed, spies | intermédiaire | ContactPage |
| DOM | rendu visible et événements | ComponentFixture, navigateur Karma | intermédiaire | QuantityInput |
| Formulaire | validité, submit, focus | Reactive Forms, DOM | intermédiaire | Contact |
| Dialog/overlay | focus, clavier, fermeture | Angular CDK, DOM global | plus intégrée | ProductImageViewer |

« Très courte » ou « intermédiaire » décrit le nombre de couches mobilisées, pas une mesure de
temps garantie.

## 23. Ce que cette suite ne prouve pas

Aucun framework E2E tel que Playwright, Cypress ou Protractor n'est configuré à cette baseline. Il
n'existe pas de cible `e2e` dans `angular.json`. Les tests Karma exécutent bien du code et du DOM
dans Chrome, mais avec services simulés et environnement contrôlé.

Ils ne prouvent donc pas à eux seuls qu'un parcours navigateur complet fonctionne avec :

```text
Angular réellement servi
  → proxy réel
  → processus Go réellement démarré
  → PostgreSQL réel
  → fichiers et services externes réels
```

Un test peut compiler le code courant alors qu'un ancien processus Go écoute encore sur le port
local. La suite de tests et le runtime manuel répondent à deux questions différentes. Les deux sont
nécessaires pour les changements qui traversent plusieurs processus.

## 24. Comment lire n'importe quel `.spec.ts`

1. Identifier le fichier de production testé à partir du nom et des imports.
2. Lire le texte du `describe` pour connaître le sujet.
3. Lire les `beforeEach` afin de comprendre l'état initial.
4. Repérer les imports standalone, providers, mocks et spies.
5. Lire le nom du `it` comme une phrase de comportement.
6. Trouver les données préparées : Arrange.
7. Trouver l'appel, le clic, le changement de signal ou le `flush` : Act.
8. Lire chaque `expect` : Assert.
9. Vérifier le nettoyage dans `afterEach` ou à la fin du cas.
10. Revenir au code de production pour relier l'attente au comportement implémenté.

Dans un grand spec comme Order Detail, lire un seul `it` à la fois. Les helpers du bas expliquent
la forme des données, mais il n'est pas nécessaire de mémoriser tous leurs champs avant de comprendre
le scénario.

## 25. Déboguer un test qui échoue

1. Lire le nom complet de la suite et du cas en échec.
2. Comparer la valeur *actual* à la valeur *expected*.
3. Situer l'échec dans Préparer, Agir ou Vérifier.
4. Contrôler la fixture DTO et les valeurs par défaut de ses helpers.
5. Pour un rendu, vérifier qu'un `detectChanges()` manque éventuellement.
6. Pour un effect, vérifier si `flushEffects()` est attendu.
7. Pour un debounce, vérifier `fakeAsync` et la durée avancée avec `tick`.
8. Pour HTTP, vérifier URL, méthode, `flush` et requêtes encore pending.
9. Exécuter le fichier ciblé pour réduire le bruit.
10. Comparer enfin le comportement attendu au code de production, puis relancer la suite globale.

Il faut corriger la cause. Ajouter un `tick()` arbitraire, supprimer une assertion ou élargir un
matcher jusqu'à ce qu'il passe masque souvent le défaut au lieu de l'expliquer.

## 26. Reconnaître un test fragile

Les risques classiques restent valables dans FoodShop :

- assertion sur un détail interne sans valeur utilisateur ou métier ;
- mock de presque toute la classe testée ;
- cas géant qui couvre dix comportements sans indiquer lequel a cassé ;
- dépendance à un test précédent ;
- attente réelle de 250 ms ou une seconde ;
- accès au réseau réel ;
- comparaison si vague qu'une mauvaise réponse passe encore.

Les patterns observés évitent largement le réseau réel et le temps réel. Les spies typés, les DTO
helpers, `HttpTestingController`, `fakeAsync`, les contrôles de focus et les tests de réponses
tardives apportent des protections précises. Certains specs très denses demandent toutefois une
lecture disciplinée, scénario par scénario.

## 27. Parcours de lecture conseillé

Pour progresser sans commencer par les pages les plus volumineuses :

1. [`product-quantity-display.spec.ts`](../../client/src/app/modules/admin/shared/product-quantity-display.spec.ts) — fonction pure ;
2. [`catalog-api.mapper.spec.ts`](../../client/src/app/modules/shop/data-access/catalog-api.mapper.spec.ts) — mapper et JSON invalide ;
3. [`contact-api.service.spec.ts`](../../client/src/app/modules/public/data-access/contact-api.service.spec.ts) — service HTTP ;
4. [`admin.guard.spec.ts`](../../client/src/app/core/guards/admin.guard.spec.ts) — injection et `UrlTree` ;
5. [`quantity-input.spec.ts`](../../client/src/app/modules/shop/shared/quantity-input/quantity-input.spec.ts) — inputs, output et DOM ;
6. [`contact.spec.ts`](../../client/src/app/modules/public/pages/contact/contact.spec.ts) — Reactive Form et erreur ;
7. [`cart-state.spec.ts`](../../client/src/app/modules/shop/state/cart-state.spec.ts) — signals et domaine ;
8. [`shop-session-coordinator.spec.ts`](../../client/src/app/modules/shop/shell/shop-session-coordinator.spec.ts) — effect ;
9. [`catalog-state.spec.ts`](../../client/src/app/modules/shop/state/catalog-state.spec.ts) — debounce et réponses concurrentes ;
10. [`product-image-viewer.spec.ts`](../../client/src/app/modules/shop/pages/catalog/product-image-viewer/product-image-viewer.spec.ts) — dialog et accessibilité.

À la fin de ce parcours, la mécanique générale doit être familière : le test construit le plus petit
environnement utile, contrôle ses dépendances, déclenche un comportement observable et formule une
attente précise. Un PASS signifie que ce contrat précis tient dans cet environnement ; un FAIL
indique exactement quel contrat doit être réexaminé.

## Points à retenir

- FoodShop utilise Jasmine, Karma, Chrome et les outils de test Angular, pas Jest ou Vitest.
- Un test se lit comme Préparer → Agir → Vérifier.
- Une fonction pure se teste sans TestBed ; Angular n'est ajouté que lorsqu'il apporte une vraie
  dépendance, de l'injection ou du rendu.
- `HttpTestingController` simule le backend et contrôle URL, méthode, body, headers et réponse.
- `ComponentFixture` relie la classe, le template et le DOM.
- `detectChanges`, `flushEffects` et `tick` répondent à trois mécanismes distincts.
- Les mappers protègent le runtime contre un JSON pourtant accepté par le compilateur TypeScript.
- Les tests de page complètent les tests de helper en vérifiant l'intégration visible.
- Les scénarios d'erreur, de focus, de réponse tardive et de nettoyage font partie du contrat.
- La suite Angular ne remplace ni une validation E2E réelle ni la vérification du processus backend
  réellement actif.
