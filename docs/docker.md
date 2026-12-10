# Installation Docker

Le Dockerfile construit Tailwind, embarque HTMX et compile Go avec SQLite.
L’image finale Distroless statique Debian 13 utilise l’UID 65532. Créer un répertoire de données sur le
disque local avec cet UID comme propriétaire et le déclarer dans
`SUPPORTOPS_DATA_PATH`. Le fichier `SUPPORTOPS_TOTP_KEY_FILE` doit être
lisible par le même UID. Renseigner `APP_ADMIN_HOST`.

```sh
docker compose build
docker compose run --rm supportops bootstrap admin@example.org
docker compose up -d
docker compose ps
```

Le port local est destiné au reverse proxy. Ajuster `mem_limit` et
`cpus` selon les mesures de l’instance. Les fichiers de clés restent hors
du contexte Docker.

Pour passer les paramètres supplémentaires, utiliser `SUPPORTOPS_ENV_FILE`
avec un fichier réservé au conteneur. Les chemins de clés et de certificats
sont des chemins internes au conteneur. Ajouter les montages de secrets
adaptés à l’installation. Le répertoire de données contient la base et ses
fichiers WAL, le sous-répertoire privé `attachments` et, si activées, les
archives du sous-répertoire `backups`.

Lorsque la CI impose un proxy HTTPS disposant d’une autorité de confiance
privée, injecter uniquement le certificat public pendant la compilation :

```sh
docker build --secret id=proxy_ca,src=/chemin/autorite-proxy.pem -t supportops:local .
```

Le certificat n’est pas copié dans l’image finale. Les téléchargements
conservent la vérification TLS.

## Empaqueter un binaire Linux déjà vérifié

Utiliser le binaire correspondant à l’architecture du moteur Docker. Pour
une release SupportOps, vérifier sa signature avant cette opération.

```sh
make docker-package BINARY=/chemin/supportops-linux-amd64 IMAGE=supportops:local
make docker-smoke IMAGE=supportops:local
```

Le test exécute la configuration de production dans un conteneur non-root,
en lecture seule et sans réseau externe. Il vérifie la disponibilité de
SQLite après les migrations et après un arrêt et un redémarrage. Cette
cible emploie la même image de base et le même point d’entrée que la
construction depuis les sources.

Si l’image est fournie sous forme d’archive, l’importer, puis employer
Compose sans relancer la compilation :

```sh
sha256sum -c supportops-image-linux-amd64.tar.gz.sha256
docker load -i supportops-image-linux-amd64.tar.gz
docker compose run --no-deps --rm supportops bootstrap admin@example.org
docker compose up -d --no-build
```

Le tag importé et `SUPPORTOPS_IMAGE` (par défaut `supportops:local`) doivent
correspondre. Une somme SHA-256 vérifie la copie. Pour une release publiée,
vérifier aussi la signature avant déploiement.
