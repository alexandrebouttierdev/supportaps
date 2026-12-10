# SupportOps

Plateforme de ticketing auto-hébergée en cours de développement. Le noyau
gère des applications distinctes, la génération des références, des sessions
administrateur et les premiers parcours de ticketing.

## Démarrage local

Prérequis de compilation : Go (version dans go.mod), GCC pour SQLite et
Node.js pour reconstruire les ressources web.

```sh
make build
APP_ENV=development bin/supportops bootstrap admin@example.org
APP_ENV=development bin/supportops
```

Ouvrir http://localhost:3000/admin. La commande d’initialisation demande le
mot de passe dans le terminal. En mode production, spécifier
`APP_ADMIN_HOST` et servir l’instance via un reverse proxy HTTPS qui
préserve le Host. Pour l’état de validation, consulter le rapport d’audit.

- [Architecture et plan](docs/architecture.md)
- [Modèle de menaces](docs/threat-model.md)
- [État des contrôles](docs/final-audit.md)

## Exploitation et fonctionnalités avancées

- [Installation](docs/installation.md) et [configuration](docs/configuration.md)
- [Comptes et rôles](docs/administrators.md)
- [API et jetons de réponse](docs/api.md)
- [Sauvegardes chiffrées](docs/backup-restore.md) et [données personnelles](docs/privacy.md)
- [DevSecOps](docs/devsecops.md) et [tests](docs/testing.md)
