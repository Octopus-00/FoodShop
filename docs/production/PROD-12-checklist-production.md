# PROD-12 — Checklist de production

## Avant installation

- [x] Cible Debian 13 stable amd64 et alternative Ubuntu documentées.
- [x] Stratégie du compte système `foodshop` documentée.
- [x] Layout, owners et modes Linux documentés.
- [x] Script de provisioning Linux versionné.
- [x] Unité systemd durcie versionnée.
- [ ] Utilisateur Linux FoodShop réellement créé sur le VPS.
- [ ] Owners et modes réellement vérifiés sur le VPS.
- [ ] Unité systemd installée, vérifiée, activée et démarrée sur le VPS.
- [ ] `systemd-analyze verify/security` exécuté sous Debian réel.
- [ ] Hardening validé sous Debian réel.
- [ ] VPS et OS approuvés.
- [ ] Accès root de secours testé et accès quotidien non-root défini.
- [ ] SSH par clé, politique de sources et pare-feu définis.
- [ ] DNS public prêt.
- [ ] Synchronisation horaire active.
- [ ] Espace disque dimensionné pour PostgreSQL, storage et sauvegardes.

## Configuration

- [ ] Aucun secret réel présent dans Git ou la documentation.
- [ ] `FOODSHOP_ENV=production`.
- [ ] `COOKIE_SECURE=true`.
- [ ] `HTTP_ADDR=127.0.0.1:8080` ou autre loopback explicite.
- [ ] Proxy de confiance limité à Caddy.
- [ ] `APP_PUBLIC_URL` en HTTPS et sans chemin inattendu.
- [ ] SMTP TLS/auth validé.
- [ ] PostgreSQL non public.
- [ ] `STORAGE_ROOT` hors du release et persistant.

## Données

- [ ] Sauvegarde Linux DB + storage automatisée et supervisée.
- [ ] Copie hors site chiffrée configurée et vérifiée.
- [ ] Backup DB + storage complet et validé avant migration.
- [ ] Restore-test récent PASS.
- [ ] Restore-test exécuté avec succès sur le VPS.
- [ ] Capacité et permissions des volumes vérifiées.
- [ ] Rétention et copie hors machine validées.

## Déploiement applicatif

- [ ] Build Angular de production PASS.
- [ ] Tests Go et Angular PASS.
- [ ] `go vet ./...` PASS.
- [ ] Binaire Go et assets Angular issus du même release approuvé.
- [ ] Caddy sert Angular et ne publie que les routes API nécessaires.
- [ ] Diagnostics et pprof restent privés.

## Migrations et bootstrap

- [x] Mécanisme sécurisé du premier Admin validé par la gate PROD-B1.
- [ ] Serveur arrêté avant le premier cutover.
- [ ] `migration-check` terminé sans erreur.
- [ ] `bootstrap-admin` confirme l'inventaire exact du schéma.
- [ ] Premier Admin créé avec la bonne adresse.
- [ ] Invitation reçue et consommée.
- [ ] Connexion Admin validée.
- [ ] `recover` désormais refusé pour cet Admin avec mot de passe.
- [ ] Aucun seed DEV exécuté.

## Démarrage et smoke tests

- [ ] TLS réel validé depuis Internet.
- [ ] SMTP réel validé depuis le VPS.
- [ ] API écoute uniquement sur loopback.
- [ ] Caddy et certificats valides.
- [ ] Home publique accessible.
- [ ] Authentification et déconnexion testées.
- [ ] Catalogue et images accessibles.
- [ ] Panier et checkout smoke-testés avec une donnée contrôlée.
- [ ] Admin Users, Products, Orders et Stock accessibles.
- [ ] Envoi d'e-mail contrôlé.
- [ ] PDF/Invoice contrôlé si une commande de test autorisée existe.

## Exploitation

- [ ] Logs sans credentials, cookies, tokens ou liens d'invitation.
- [ ] Alertes backup et restore-test actives.
- [ ] Monitoring externe HTTP/DB défini et testé.
- [ ] Procédure de rollback applicatif documentée et répétée.
- [ ] Contacts d'incident et fenêtre de maintenance connus.
- [x] Chargement `.env` optionnel et priorité de l'environnement process implémentés.
- [x] Politique systemd et `EnvironmentFile` versionnée.
- [ ] `systemctl enable/start` et arrêt gracieux validés sur le VPS.
