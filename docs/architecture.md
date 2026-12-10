# Architecture de SupportOps

Un processus Gin expose le portail, l'administration et l'API. Les templates et
ressources compilées sont embarqués. GORM exécute des opérations paramétrées
sur SQLite. Les écritures sont sérialisées au démarrage par un pool d'une
connexion. Les pièces jointes seront rangées hors de l'arborescence publique.

## Plan de réalisation et points de contrôle

1. Valider le démarrage, la configuration, les migrations SQL et les assets.
2. Valider les sessions administrateur, Argon2id, CSRF, TOTP, les rôles et l'audit.
3. Valider les domaines enregistrés, les clés révocables et le cloisonnement.
4. Valider les séquences concurrentes, transitions, conversations, relations,
   checklists et pièces jointes.
5. Valider les huit routes API, puis la confirmation des liens et la propriété
   des tickets dans le portail.
6. Valider les notifications atomiques, reprises et échéances persistantes.
7. Valider les parcours d'administration, le Kanban et les filtres.
8. Restaurer une sauvegarde et vérifier le déploiement Docker et systemd.
9. Exécuter les suites, scanners et mesures, puis consigner l'audit.

À chaque étape, lancer les contrôles existants, ajouter les tests de régression
nécessaires et corriger les échecs avant de poursuivre.

## Modèle de données

Une application possède plusieurs domaines uniques et un compteur de références.
Une clé API appartient à une application. Un client est identifié dans son
application. Un ticket appartient à une application et, pour le support client,
à un client du même périmètre. Les messages héritent du périmètre du ticket et
portent une visibilité. Les opérations d'idempotence appartiennent à une clé
API. Les sessions et les jetons portent un périmètre adapté à leur public.
Les événements d'audit et la file de notifications sont persistés dans SQLite.
