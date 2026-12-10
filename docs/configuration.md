# Configuration

Le service lit son environnement. Charger explicitement les variables lors
d’un lancement manuel. systemd utilise son fichier `EnvironmentFile`.

| Variable | Usage |
| --- | --- |
| APP_ENV | `production` par défaut. `development` permet HTTP local. |
| APP_ADMIN_HOST | Domaine exact de l’administration et de l’API. |
| APP_HOST | Adresse d’écoute. Valeur par défaut `127.0.0.1`. |
| APP_PORT | Port HTTP interne. Valeur par défaut `3000`. |
| DATABASE_PATH | Fichier SQLite sur le disque local. |
| ATTACHMENTS_PATH | Répertoire privé. Par défaut `attachments` près de SQLite. |
| TOTP_KEY_FILE | Fichier UTF-8 d’une clé de 32 octets encodée en Base64, requis en production. |

Créer les fichiers de secrets avec un masque `umask 077`. Donner uniquement au
compte du service l’accès en lecture. Sauvegarder la clé TOTP séparément de la
base. Pour SMTP, voir [le guide SMTP](smtp.md).

Le fichier [.env.example](../.env.example) répertorie les paramètres
disponibles. Consultez les guides [SMTP](smtp.md), [supervision](monitoring.md)
et [sauvegarde](backup-restore.md) pour les fichiers de clés et de secrets.
`APP_TIMEZONE` définit le fuseau des formulaires d’échéance et de rappel.
`DATA_RETENTION_DAYS` active la purge des anciens tickets clients fermés.
