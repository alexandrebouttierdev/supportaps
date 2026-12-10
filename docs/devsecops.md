# DevSecOps

Les workflows CI vérifient les ressources embarquées, les dépendances Go,
les tests avec le détecteur de courses et le parcours Playwright. Les
analyses de sécurité sont exécutées sur les runners, dont les rapports
SARIF ou JSON sont rattachés au job quand l’outil les produit.

| Contrôle | Fonction |
| --- | --- |
| Govulncheck et OSV | Dépendances Go, sources et fichiers de verrouillage |
| Gosec et CodeQL | Analyse statique, avec Gosec disponible indépendamment de CodeQL |
| Gitleaks | Historique Git complet, secrets masqués dans les rapports |
| Trivy et Hadolint | Image, configuration, systèmes de fichiers et recette Docker |
| ZAP | Analyse passive sur une instance de test locale au runner |
| Syft, SHA-256 et Cosign | SBOM, intégrité des fichiers et signature OIDC |

Trivy retourne une erreur pour les sévérités haute ou critique. Govulncheck
et OSV peuvent bloquer également d’autres niveaux signalés. Toute exception
doit être revue avant publication, justifiée, associée à un responsable et
limitée dans le temps. Les workflows épinglent les actions à un SHA.
Les outils utilisés comme images de CI portent une version explicite.

Protéger l’environnement GitHub nommé `release` par une validation, limiter
les tags `v*` aux mainteneurs et activer les alertes Code Scanning lorsque
le plan du dépôt le permet. Le job de publication dispose des droits
d’écriture et de l’accès OIDC après les vérifications. Il signe les
artefacts, la liste des sommes et le manifeste OCI. Les scripts natifs
valident l’identité GitHub Actions et les sommes avant installation.

Les parcours authentifiés sont vérifiés par Playwright et par les tests HTTP
Go. Le contrôle passif ZAP vise l’instance jetable et ne reçoit aucun accès
aux installations déployées.

### Interprétation du profil HTTP passif

Les règles ZAP 10049, 10109, 10110, 10111 et 10112 restent visibles dans
le rapport. Elles signalent respectivement les réponses volontairement
non stockables, la présence de JavaScript, l’analyse statique générique
du fournisseur HTMX, le formulaire de connexion et le cookie de session.
HTMX est servi localement avec `allowEval=false` et une CSP sans
`unsafe-eval`. Une nouvelle règle d’avertissement ou un échec ZAP
bloque la validation.

### Justifications ciblées de Gosec

Les annotations sont limitées à l’instruction examinée. L’ouverture
d’une archive de restauration et la création du dossier de sauvegarde
utilisent les chemins autorisés par l’opérateur local. La sérialisation
de paramètres SMTP reste en mémoire et précède le chiffrement AEAD.
Le SHA-1 est limité à HMAC pour TOTP RFC 6238, afin de préserver la
compatibilité avec les authentificateurs configurés. Le mainteneur
SupportOps revoit ces quatre justifications avant le 31 mars 2027 ou
lors d’un changement de protocole ou de frontière de confiance.
