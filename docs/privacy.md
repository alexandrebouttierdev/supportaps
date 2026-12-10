# Données personnelles

Le portail permet d’exporter le profil, les tickets et les échanges publics
par pages. Les pièces jointes restent téléchargeables depuis leur ticket.
Les notes internes sont exclues de l’export. Un client authentifié peut
enregistrer une demande de suppression. Après traitement par un administrateur,
les tickets, messages, sessions et liens de connexion de ce compte dans
l’application sont retirés. Les fichiers privés sont purgés après un délai
de 24 heures pour éviter de perturber un instantané en cours.

`DATA_RETENTION_DAYS` limite la conservation des tickets clients fermés.
La valeur `0` désactive cette purge. Cette règle garde les profils clients
et les tickets encore ouverts. Les archives préexistantes suivent leur
propre rétention. Les anciennes notifications enregistrées avant
l’introduction de leur périmètre applicatif doivent être examinées lors
d’une demande impliquant des données historiques. La suppression de fichiers
ne garantit pas l’écrasement physique des blocs du disque, notamment sur
SSD ou dans un système de stockage avec snapshots.

L’exploitant définit les durées, vérifie les demandes et documente les
autres copies de données. Le journal d’audit conserve des identifiants
techniques. Les messages transmis à un fournisseur SMTP et les données
copiées dans d’autres outils relèvent aussi de la politique de l’exploitant.
