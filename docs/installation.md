# Installation

Pour un poste de développement, suivre le [README](../README.md). En
production, choisir [Docker Compose](docker.md) ou l’installation native
[systemd](systemd.md). Les deux modes utilisent le même binaire avec
SQLite embarqué et ne requièrent pas de service de base de données.

Configurer les domaines et la terminaison TLS comme décrit dans le guide
[multi-domaines](multi-domains.md). Créer le premier compte par `bootstrap`
sur une instance à l’arrêt. Conserver les codes TOTP de récupération hors
ligne et vérifier l’envoi SMTP du premier portail.
