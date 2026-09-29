# PROD-05 — Runbook Disaster Recovery

1. Déclarer l'incident et suspendre prune, déploiements et migrations.
2. Ne jamais restaurer sur le VPS compromis.
3. Choisir dans le repository distant un snapshot exact dont reçu et check sont
   PASS, noter son identifiant et son backup ID, puis récupérer les clés par la
   procédure break-glass indépendante. Ne jamais utiliser un `latest` implicite
   pendant un sinistre.
4. Créer un VPS sain, le mettre à jour et installer PostgreSQL 17, Caddy,
   restic, libarchive-tools, Python, jq et acl.
5. Provisionner FoodShop et `foodshop-backup` sans créer de secret.
6. Recréer les rôles avec le SQL versionné ; injecter les passwords séparément.
7. Restaurer `foodshop.env` depuis sa source d'autorité ou sa copie age.
8. Restaurer cet identifiant restic exact dans une zone privée et valider
   `COMPLETE`, layout, metadata, SHA, `pg_restore --list` et tar.
9. Créer la DB depuis `template0` UTF-8 et restaurer avec `--exit-on-error
   --single-transaction --no-owner --no-privileges`.
10. Extraire le Storage dans un nouveau dossier, contrôler manifest et
    références DB, puis appliquer owner `foodshop:foodshop`, dossiers `0750` et
    fichiers `0600`.
11. Déployer exactement la release du metadata, sans appliquer aveuglément des
    migrations plus récentes.
12. Installer systemd, démarrer sur loopback et valider `/health`, `/ready`,
    login, catalogue, images, commande et facture/PDF.
13. Configurer Caddy ; sans état restauré, laisser ACME réémettre les certificats.
14. Tester via hosts ou domaine temporaire, puis basculer DNS seulement après
    readiness et smoke tests.
15. Réactiver monitoring, backup et restore-test ; mesurer les RPO/RTO réels.

Le restore-test ne cible jamais la DB de production et n'extrait jamais au-dessus
du Storage actif.
