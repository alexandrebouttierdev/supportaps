# SQLite

Chaque connexion active WAL et les clés étrangères. Le pool contient une
connexion. Les transactions d’écriture commencent en mode immédiat. Les
dates sont stockées en secondes UTC depuis l’époque Unix.

Le compteur de références et la création du ticket partagent une transaction.
Les identifiants externes ne remplacent jamais le filtre par application,
type et propriétaire. La clé étrangère composite de tickets protège
également l’association d’un client avec un ticket de son application.

Utiliser un système de fichiers local. Sauvegarder SQLite à l’aide de son
API de sauvegarde ou de `VACUUM INTO`, puis vérifier la cohérence avec les
pièces jointes. Une copie isolée du fichier principal actif est insuffisante.
