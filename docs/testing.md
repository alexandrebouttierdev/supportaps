# Tests

`make test` exécute la suite Go, `make test-integration` rejoue les parcours
HTTP et SQLite, `make test-race` active la détection de courses et `make
coverage` mesure la couverture globale. Les tests utilisent une base
SQLite temporaire. Ils vérifient notamment l’isolation des applications,
la confidentialité des notes, la confirmation des liens et la portée des
jetons de réponse. Les tests en navigateur restent à compléter.

Le scénario Playwright utilise une instance jetable, un mot de passe
aléatoire et un Chromium local ou fourni par Playwright. Il couvre la
connexion, la création d’application et de clé API, la création et la réponse
via API, la note interne, le changement de statut et une vue mobile sombre.
Les tests Go vérifient également la restauration chiffrée, les rôles par
application, la confidentialité des fichiers et des exports, et la
réexécution de l’ordonnanceur.
