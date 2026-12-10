# Rapport d’audit

L’archive Docker AMD64 et les sources sont disponibles pour validation.
La qualification complète précède toute publication d’une release.

## Périmètre réalisé

- Monolithe Gin/GORM, SQLite en WAL, migrations versionnées et binaire avec
  templates Go, HTMX et Tailwind embarqués.
- Administration avec Argon2id, TOTP chiffré, codes de récupération,
  sessions révocables, CSRF, limites d’authentification persistantes et rôles.
  Les agents et lecteurs sont limités aux applications affectées.
- Applications dynamiques, domaines, branding, archivage, clés hachées
  et jetons de réponse par ticket. Portail à lien confirmé par POST.
- Tickets internes et clients, statuts, notes privées, priorité,
  affectation, échéance, rappels, récurrence, checklists et relations avec
  résolution groupée confirmée. Statistiques, filtres, Kanban, catégories,
  étiquettes et réponses prédéfinies.
- Fichiers image en flux avec quotas et visibilité interne ou publique.
  Les fichiers restent hors des assets publics et sont servis en téléchargement.
- Outbox SQLite, TLS implicite ou STARTTLS obligatoire, surcharges SMTP
  chiffrées vers des destinations autorisées, emails texte et HTML, test
  SMTP et relance administrative.
- Sauvegardes chiffrées age, planification et rétention. Restauration validée
  sur destination neuve. Export public et demandes de suppression cloisonnés.
- Sondes de santé, métriques optionnelles protégées, Dockerfile, Compose,
  unité systemd, scripts et workflows de vérification et publication.

Dépendances principales : Go 1.27.5, Gin 1.12.0, GORM 1.31.2,
pilote GORM SQLite 1.6.0 et go-sqlite3 1.14.53, age 1.4.0,
Tailwind CSS 4.3.5, HTMX 2.0.11 et Playwright 1.65.2 pour les tests.

## Contrôles effectués

- Tests Go et détecteur de courses réussis, avec de vraies bases SQLite
  temporaires. Couverture globale observée : 40,3 % avant l’ajout des
  métriques et de la dernière limitation d’authentification. Objectif : 80 %.
- Tests ciblés sur la restauration d’un instantané WAL, les archives
  tronquées, les rôles, la révocation, la confidentialité des notes et
  fichiers, l’export public, les références concurrentes et les jetons.
- Chromium a exécuté un parcours de bout en bout comprenant la connexion,
  la configuration d’une application, la clé API, la création et les réponses,
  le changement de statut et une vue mobile sombre.
- Actionlint s’est exécuté sans diagnostic sur les workflows examinés.
  Govulncheck, OSV et npm audit n’ont signalé aucune vulnérabilité lors
  de leur exécution locale. OSV a examiné les verrous Go et npm.
- Gitleaks a analysé l’instantané des sources. Un vecteur de test TOTP
  public déclenchait une alerte générique. Il est désormais construit à
  partir du vecteur RFC et la nouvelle analyse ne signale aucun secret.
- L’image Docker AMD64 importable utilise distroless, l’UID 65532 et le
  même point d’entrée que la cible compilée depuis les sources. Le test
  en configuration de production a vérifié les migrations, l’arrêt
  gracieux, le redémarrage et la persistance SQLite. L’archive a été
  exportée, réimportée et vérifiée par SHA-256.
- Le test Go de production vérifie le TOTP, le refus de rejeu des codes,
  les attributs du cookie et la persistance de la limite d’authentification
  entre deux instances. Les manifestes des images Docker épinglées
  contiennent les variantes Linux AMD64 et ARM64.
- Les premiers contrôles avaient trouvé GO-2026-5676 dans quic-go 0.59.0.
  Le passage à 0.59.1 a supprimé l’alerte. L’ajout de l’index de parcours a
  réduit fortement le coût de la première page à 100 000 tickets.
- Gosec a lancé un contrôle incomplet après saturation du disque. Le
  rapport partiel signale des chemins calculés ou configurés, une lecture
  gzip sans borne, la sérialisation d’un secret avant chiffrement et SHA-1
  dans le protocole TOTP. La restauration limite désormais la lecture de
  la fin du flux et vérifie l’espace avant extraction. Les téléchargements
  sont confinés à la racine des pièces jointes. Les alertes restantes et
  la couverture des analyses SSA doivent être revues sur un runner.
- Le format de chaque script d’installation a passé `sh -n`. Le script natif et la matrice
  GitHub Actions exécutent le contrôle sur des runners systemd AMD64 et
  ARM64. L’environnement local ne peut pas créer `/run/systemd`.
- La construction multi-étape Docker a compilé les ressources frontend
  avec le certificat de proxy passé en secret BuildKit. Le moteur a
  manqué d’espace pendant la création du volume temporaire du compilateur
  Go. Le test du runtime a utilisé le binaire construit sur l’hôte.

## Qualification restante

| Gravité | Point |
| --- | --- |
| Haute | Les workflows distants, la publication signée, l’ARM64 et la construction complète de l’image doivent réussir avant publication. Le stockage de l’environnement local a limité plusieurs tentatives Docker et de compilation. |
| Haute | Exécuter Gosec, Trivy, CodeQL et le contrôle ZAP sur les runners, puis vérifier les résultats OSV et Gitleaks sur la révision Git de publication. Aucun résultat distant n’est disponible. |
| Moyenne | La couverture Go est en dessous de l’objectif. La suite navigateur doit être étendue à tous les modes de connexion et aux parcours SMTP et de restauration. |
| Moyenne | Valider une livraison SMTP réelle derrière les relais et le filtrage sortant de l’installation. Le contrôle local porte sur le routage, la file et le format MIME. |
| Moyenne | Mesurer les écritures HTTP soutenues, les transferts, la mémoire en durée et les performances sur le serveur Debian cible. Le test SQLite porte sur la première page et la sonde HTTP sur `/ready`. |
| Moyenne | Les demandes d’effacement ne réécrivent pas les sauvegardes. Une copie de base plus ancienne reste régie par la rétention et la politique de l’exploitant. |
| Faible | La recherche actuelle est paramétrée sur le sujet et la référence. Elle n’utilise pas d’index de recherche plein texte. |

Installation de validation : [Docker](docker.md) ou [systemd](systemd.md).
Rejouer les [tests](testing.md), les [analyses](devsecops.md) et les
[mesures](performance.md) sur la révision destinée à la publication.
