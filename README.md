<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.svg">
  <img src=".github/assets/banner-light.svg" width="100%" alt="SupportOps : le support de vos applications, dans un seul processus. Un binaire Go, un fichier SQLite, des domaines cloisonnés.">
</picture>

<br><br>

[![CI](https://img.shields.io/github/actions/workflow/status/alexandrebouttierdev/supportaps/ci.yml?branch=validation%2Fproduction&label=CI&style=flat-square&labelColor=1d1d1b)](https://github.com/alexandrebouttierdev/supportaps/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.27-34342f?style=flat-square&labelColor=1d1d1b&logo=go&logoColor=00ADD8)
![SQLite](https://img.shields.io/badge/SQLite-embarqu%C3%A9-34342f?style=flat-square&labelColor=1d1d1b&logo=sqlite&logoColor=white)
![Gin](https://img.shields.io/badge/Gin-HTTP-34342f?style=flat-square&labelColor=1d1d1b)

**[Page](https://alexandrebouttierdev.github.io/supportaps/)** · **[Aperçu](#aperçu)** · **[Fonctionnalités](#fonctionnalités)** · **[Installation](#installation)** · **[Développement](#développement)** · **[Documentation](#documentation)**

</div>

---

SupportOps tient le support de **plusieurs applications** dans un seul processus : portail public, administration, API et fichiers. Chaque application a ses domaines, ses clients, ses clés et ses tickets. L’administration écoute un autre nom que le portail.

<table>
<tr>
<td width="33%" valign="top">

**Un seul processus**

Binaire Go, templates embarqués, SQLite dans un fichier. Pas de serveur de base à installer à côté.

</td>
<td width="33%" valign="top">

**Cloisonné**

Une session, une clé ou un domaine ne donne pas les tickets d’une autre application. Les notes internes restent côté équipe.

</td>
<td width="33%" valign="top">

**Exploitable**

Docker ou systemd, sauvegardes chiffrées age, comptes à rôles et TOTP en production. Le mot de passe initial se saisit au terminal.

</td>
</tr>
</table>

Les captures ci-dessous viennent de l’interface réelle, avec des données d’exemple. Aucune clé, aucun mot de passe et aucun secret TOTP n’y figurent.

## Aperçu

### Portail

Le domaine public affiche le nom, le texte et les couleurs de l’application.

![Portail Atelier Lumen, données d’exemple](site/screens/accueil.webp)

### Connexion administrateur

Réservée au domaine d’administration. Le champ mot de passe est vide sur la capture.

![Formulaire de connexion, adresse d’exemple](site/screens/connexion.webp)

### File des tickets

Filtres et références. La création et la modification ont leur page. Sur un écran étroit, la grille défile.

![File des tickets sur un large écran](site/screens/file.webp)

![Même file, largeur d’un téléphone](site/screens/file-mobile.webp)

### Fiche

Conversation, note interne, pièces jointes et statut. La note n’est pas renvoyée au client.

![Fiche LUM-000001, échange d’exemple](site/screens/fiche.webp)

### Réglages de l’application

Description du portail, couleurs, domaine principal. Les catégories, étiquettes et réponses prédéfinies sont sur la même page.

![Réglages du portail Atelier Lumen](site/screens/reglages.webp)

La [page du projet](https://alexandrebouttierdev.github.io/supportaps/) reprend ces captures dans une présentation plus longue.

## Fonctionnalités

### Applications

- Domaine principal, domaines supplémentaires, activation et archivage.
- Préfixe de référence, branding, catégories, étiquettes et réponses prédéfinies.
- Clé d’API en lecture ou en lecture-écriture, montrée une fois, stockée en empreinte SHA-256.

### Tickets

- Tickets clients et tickets internes, conversation et pièces jointes PNG, JPEG, GIF ou WebP.
- Statuts, priorité, catégorie, responsable, échéance, rappels, checklist et liens entre tickets.
- File filtrable, statistiques et Kanban.
- Notes internes exclues du portail et de l’API.

### Comptes

- Rôles super administrateur, administrateur, agent et lecteur, par application pour les comptes délégués.
- Mot de passe Argon2id, sessions révocables. En production, TOTP et codes de secours pour le premier compte.
- Portail client par lien de confirmation, lorsque le SMTP est configuré.

### API

Huit routes sous `/api/v1`, sur le domaine d’administration. Le jeton de réponse lie une clé d’écriture à un seul ticket. Le détail est dans [docs/api.md](docs/api.md).

### Exploitation

- Notifications SMTP TLS, file persistante et nouvel essai.
- Sauvegardes age planifiées, rétention et restauration vérifiée.
- Export et effacement des données personnelles, rétention réglable.
- Image Docker en lecture seule, ou unité systemd avec un compte dédié.

## Installation

Prérequis de compilation : Go (version dans `go.mod`), GCC pour SQLite et Node.js pour reconstruire les ressources web.

```sh
make build
APP_ENV=development bin/supportops bootstrap admin@example.org
APP_ENV=development bin/supportops
```

La commande `bootstrap` demande le mot de passe dans le terminal. Ouvrir ensuite http://localhost:3000/admin.

En production, fixer `APP_ADMIN_HOST` et servir l’instance derrière un reverse proxy HTTPS qui conserve l’en-tête Host. Le domaine du portail est celui de l’application, pas celui de l’administration.

- [Docker Compose](docs/docker.md) : image Distroless, volume de données, clé TOTP montée en secret.
- [systemd](docs/systemd.md) : compte système, fichier d’environnement et, pour une release, `scripts/install.sh <version> <domaine-admin>` après vérification de la signature.
- [Installation](docs/installation.md) et [configuration](docs/configuration.md).

> [!IMPORTANT]
> Ne placez pas de secret dans le dépôt, les journaux ou les captures. Les adresses `@example.org` des images sont fictives.

## Développement

```sh
make lint
make test
make test-race
make test-e2e
```

`make assets` reconstruit la feuille Tailwind et copie HTMX. La CI refuse un écart sur `web/static`. Les règles du dépôt sont dans [AGENTS.md](AGENTS.md) : noms de code en anglais, interface et guides en français.

| Dossier | Contenu |
|---|---|
| `cmd/supportops` | Binaire : service HTTP, bootstrap, comptes, sauvegarde |
| `internal/` | Base, tickets, sécurité, notifications, serveur |
| `web/` | Templates, feuille Tailwind, ressources embarquées |
| `deployments/` | Unité systemd |
| `docs/` | Guides d’installation, d’API et de sécurité |
| `site/` | Page statique publiée par [`.github/workflows/pages.yml`](.github/workflows/pages.yml) |

## Documentation

| Document | Contenu |
|---|---|
| [Architecture](docs/architecture.md) | Processus, données, plan de réalisation |
| [Modèle de menaces](docs/threat-model.md) | Frontières et hypothèses |
| [Sécurité](docs/security.md) | Sessions, clés, jetons, journaux |
| [Comptes et rôles](docs/administrators.md) | Création et délégation |
| [API](docs/api.md) | Routes, jetons de réponse, limites |
| [Sauvegardes](docs/backup-restore.md) | Archives age |
| [Données personnelles](docs/privacy.md) | Export, effacement, rétention |
| [Tests](docs/testing.md) | Suites et parcours navigateur |
| [DevSecOps](docs/devsecops.md) | Contrôles de la chaîne |
| [État des contrôles](docs/final-audit.md) | Point de validation |
