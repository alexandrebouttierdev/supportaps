# Sauvegarde et restauration

L’archive age contient un instantané SQLite obtenu avec `VACUUM INTO`, les
fichiers qui y sont référencés et un manifeste indiquant la date et la
version du format. La base active reste en WAL. Une sauvegarde échoue
si un fichier référencé manque ou si sa taille diffère. L’instantané
temporaire en clair est créé dans un répertoire privé du volume de sortie et
supprimé à la fin de la commande. Après une coupure brutale, vérifier les
répertoires temporaires `.supportops-backup-*` de ce volume avant de les purger.

## Clé de chiffrement

Générer une identité hybride ML-KEM/X25519 sur un poste de
restauration avec age 1.4 ou ultérieur et
`age-keygen -o supportops.agekey`. Les sauvegardes X25519 existantes
restent restaurables avec leur identité d’origine. Configurer uniquement le destinataire
public imprimé par la commande dans `BACKUP_RECIPIENT`. Conserver l’identité
privée, les clés TOTP et de chiffrement des emails, ainsi que la configuration
du service dans une sauvegarde séparée. age chiffre et authentifie les
données de l’archive. La provenance de l’archive dépend du canal de stockage
et des droits d’accès au stockage de sauvegarde.

## Sauvegarde planifiée ou manuelle

Avec `BACKUP_ENABLED=true`, le service publie les archives dans
`BACKUPS_PATH`, toutes les 24 heures par défaut. Après redémarrage,
il repart de la date de la dernière archive publiée. La rétention
`BACKUP_RETENTION_DAYS` s’applique après la réussite d’une sauvegarde. Les
pièces jointes référencées sont immuables et ont été synchronisées avant
la validation de leur ligne SQLite.

Pour une sauvegarde manuelle avec le service arrêté :

```sh
supportops backup /var/lib/supportops/backups/manuelle.tar.gz.age
```

Répliquer les archives vers un emplacement extérieur et vérifier régulièrement
une restauration hors production. Le programme conserve le fichier de verrou
au côté de la base pour exclure deux processus SupportOps sur la même installation.

## Restauration

Arrêter le service et préparer une destination neuve. Conserver l’ancienne
base, ses fichiers WAL éventuels et ses pièces jointes pour le retour arrière.
Fournir au binaire le même utilisateur système que celui du service :

```sh
DATABASE_PATH=/var/lib/supportops/restore/supportops.db \
ATTACHMENTS_PATH=/var/lib/supportops/restore/attachments \
supportops restore /srv/backups/supportops.tar.gz.age /run/secure/supportops.agekey
```

Le binaire contrôle l’authenticité de l’archive, l’intégrité SQLite et la
correspondance des pièces jointes avant leur publication. Il refuse de
remplacer une destination existante. En cas d’interruption entre la
publication des fichiers et celle de la base, utiliser une nouvelle
destination de restauration et examiner le répertoire partiellement publié.

Configurer le service pour lire le nouvel emplacement et lui fournir les
clés nécessaires au TOTP et aux emails. Vérifier `/ready`, la connexion
administrateur et l’ouverture d’une pièce jointe. Conserver l’ancienne
destination jusqu’à la fin de ces vérifications.
