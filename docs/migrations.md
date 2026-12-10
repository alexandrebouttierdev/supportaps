# Migrations

Les scripts SQL dans `internal/database` sont embarqués et appliqués dans
une transaction. La table `schema_migrations` trace leur version et leur
date. Lancer `make migrate` ou `supportops migrate`. Le démarrage applique
également les migrations nécessaires. Pour revenir à un binaire plus
ancien après changement de schéma, restaurer une sauvegarde cohérente.
