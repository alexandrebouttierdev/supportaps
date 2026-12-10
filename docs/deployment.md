# Déploiement

Utiliser une instance par base et un volume local pour SQLite et les
pièces jointes. Le reverse proxy termine HTTPS, transmet le Host original
et n’expose pas le port de service sur Internet. Préparer les domaines et
les certificats auprès de l’infrastructure avant de les enregistrer dans
l’administration.

Choisir [Docker](docker.md) ou [systemd](systemd.md). Utiliser un compte
système sans privilèges, injecter les clés TOTP et SMTP depuis des fichiers
protégés et activer les [sauvegardes](backup-restore.md). Vérifier que les
domaines publics et le domaine d’administration correspondent à la
configuration. Tester le SMTP, le portail, l’API et une restauration sur
une instance isolée avant de recevoir de vraies demandes.
