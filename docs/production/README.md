# Mise en production FoodShop

Ce dossier décrit la cible de production, son exploitation et les contrôles qui doivent être
terminés avant l'ouverture publique. Il ne contient aucun secret : les domaines, comptes,
adresses et credentials réels appartiennent exclusivement au gestionnaire de secrets de
l'hébergement.

## Architecture cible actuelle

```text
Internet
  → Caddy (HTTPS public)
    → Angular statique
    → API Go sur loopback
      → PostgreSQL privé
      → STORAGE_ROOT persistant
      → SMTP sortant
```

Angular et l'API sont publiés sous la même origine. PostgreSQL et les diagnostics Go ne sont
pas exposés directement à Internet.

## Parcours documentaire

1. [Architecture d'hébergement](PROD-01-architecture-hebergement.md)
2. [Serveur Linux, filesystem et systemd](PROD-02-serveur-linux-systemd.md)
3. [PostgreSQL, migrations et premier Admin](PROD-03-postgresql-migrations-bootstrap.md)
4. [Backup Linux et restauration](PROD-04-backup-linux-et-restauration.md)
5. [Disaster Recovery](PROD-05-disaster-recovery.md)
6. [Checklist de production](PROD-12-checklist-production.md)

## État

| Domaine | État | Commentaire |
|---|---|---|
| Architecture logique | READY | Frontières réseau et composants identifiés |
| Bootstrap premier Admin | READY | CLI locale, schéma read-only et récupération stricte |
| Cible Linux et layout | READY dans le dépôt | Debian 13 amd64 recommandée, VPS non provisionné |
| Unité systemd et politique `EnvironmentFile` | READY dans le dépôt | Validation Debian réelle encore ouverte |
| Backup Linux et restic | READY dans le dépôt | Repository et exercice VPS réels encore ouverts |
| Choix VPS et durcissement SSH | PARTIAL | Fournisseur et politique SSH encore ouverts |
| Pare-feu et supervision VPS | PARTIAL | Principes définis, règles finales à écrire |
| Secrets de production | BLOCKER avant déploiement | Valeurs réelles à créer hors Git |

La phase de bootstrap a été conçue sur la baseline historique
`553e55a99634c5cf9a64669b971637af6599f219`. Les procédures restent toutefois définies par
le HEAD déployé et par son inventaire de migrations, jamais par ce SHA.

## Règles communes

- Ne jamais committer `.env`, mot de passe, token, clé SMTP, DSN ou cookie secret.
- Restaurer et tester les sauvegardes avant une migration de production.
- Vérifier l'inventaire exact des migrations avant le bootstrap.
- Conserver PostgreSQL et `STORAGE_ROOT` sur des volumes persistants sauvegardés ensemble.
- Ne jamais utiliser les commandes `dev-seed-*` en production.
- Ne pas démarrer l'API publique tant que le bootstrap initial n'est pas validé.

## Checklist globale

- [ ] VPS, OS et politique de mises à jour choisis.
- [ ] SSH durci et accès d'exploitation nominatifs.
- [ ] Pare-feu limité à SSH, HTTP et HTTPS selon la politique retenue.
- [ ] DNS et certificats HTTPS validés.
- [ ] PostgreSQL privé, sauvegardé et restauré en test.
- [ ] `STORAGE_ROOT` persistant, sauvegardé et restauré en test.
- [ ] SMTP de production validé.
- [ ] Migrations appliquées puis inventaire exact vérifié.
- [ ] Premier Admin créé par `bootstrap-admin`.
- [ ] Invitation consommée et récupération bootstrap ensuite refusée.
- [ ] Diagnostics accessibles uniquement localement.
- [ ] Logs et alertes vérifiés sans données sensibles.

Les étapes VPS futures appliqueront le provisioning réel, la rotation des secrets, le firewall,
la supervision externe et la configuration du repository distant décrits par ces runbooks.
