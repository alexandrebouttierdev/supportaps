# Installation native

Compiler sur une machine disposant de Go et de GCC. Copier le binaire
dans `/usr/local/bin/supportops` et créer un utilisateur système dédié
nommé `supportops`. Créer `/etc/supportops/supportops.env` à partir de
`.env.example`. Stocker la base dans `/var/lib/supportops`, sous la
propriété du compte du service.

Générer la clé TOTP avec `openssl rand -base64 32` et la stocker dans un
fichier accessible en lecture au compte du service. Lancer
`supportops bootstrap adresse@example.org` depuis un terminal avec le
même environnement et sous le compte du service. Ajouter le secret TOTP
à l’authentificateur et conserver les codes de récupération hors ligne.

Installer `deployments/systemd/supportops.service` dans
`/etc/systemd/system`, puis exécuter `systemctl daemon-reload` et
`systemctl enable --now supportops`. Vérifier `systemctl status supportops`
et `/ready` sur le port local. La configuration des domaines et des
certificats appartient au reverse proxy.

## Installation et mise à jour depuis une release

Sur Debian ou Ubuntu, installer curl, OpenSSL, Cosign et les outils
système standard. Utiliser les scripts de la même version que la release :

```sh
sudo scripts/install.sh v1.2.3 support-admin.example.org
sudo scripts/update.sh v1.2.4
sudo scripts/uninstall.sh
```

L’installation vérifie la signature de la liste des sommes puis les fichiers
téléchargés. Le service peut démarrer avant la création du premier compte.
Arrêter le service pendant `bootstrap` pour libérer son verrou.

Configurer `BACKUP_RECIPIENT` avant une mise à jour. Le script standard
sauvegarde l’instance à l’arrêt et garde une copie froide de SQLite jusqu’à
validation du nouveau démarrage. Sur une installation aux chemins personnalisés,
effectuer la sauvegarde et le changement de binaire manuellement. La
désinstallation conserve la configuration, les données et le compte système.

Le scénario `scripts/systemd-smoke.sh` installe l’unité sous son nom réel,
initialise une instance de production isolée et vérifie les migrations,
l’arrêt gracieux et la persistance après redémarrage. Il est destiné à un
runner Linux vierge où systemd est PID 1. Le workflow natif l’exécute
en AMD64 et en ARM64. Le script refuse tout hôte ayant déjà une
installation SupportOps.
