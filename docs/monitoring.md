# Supervision

`/health` indique si Gin répond. `/ready` vérifie la disponibilité de SQLite.
`/version` renvoie la version compilée. Les logs JSON incluent la route
paramétrée, le statut HTTP, la durée et un identifiant de requête. Configurer
le proxy pour éviter de journaliser les paramètres des liens de connexion.

Pour activer `/metrics`, utiliser `METRICS_ENABLED=true` et
`METRICS_TOKEN_FILE` avec un jeton aléatoire d’au moins 32 caractères. La
sonde envoie ce jeton en `Authorization: Bearer` sur le domaine
d’administration. Les métriques agrègent les requêtes, les erreurs, les
durées, la file SMTP et l’état du runtime Go sans étiquettes par client.
`LOG_LEVEL` et `LOG_FORMAT` règlent la journalisation.
