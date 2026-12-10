# Modèle de menaces de conception

Le reverse proxy termine TLS et préserve le Host. Le Host est comparé aux
domaines autorisés et ne sert jamais de source libre pour les liens sortants.
Aucun en-tête transmis par un proxy ne doit être cru sans configuration de
confiance. SQLite et les fichiers privés restent accessibles au seul compte
du service. SMTP est une sortie réseau privilégiée.

| Surface | Risque | Contrôle à valider |
| --- | --- | --- |
| API | Accès inter-applications, rejeu | Clé hachée et bornée, requêtes filtrées, idempotence |
| Portail | Accès à un autre client, fuite de notes | Session liée au domaine, projection publique |
| Formulaires | CSRF, XSS | Jeton lié à la session, templates échappés, CSP |
| Administration | Vol de compte | Argon2id, TOTP, limitation des tentatives, révocation |
| Liens email | Consommation par aperçu | Affichage en GET, consommation atomique en POST |
| Téléversement | Fichier actif ou épuisement disque | Quotas, liste de types autorisés, téléchargement privé |
| SMTP | SSRF ou vol de secrets | Destinations autorisées, TLS authentifié, clé externe |
| Sauvegardes | Perte ou divulgation des données | Instantané WAL, chiffrement et test de restauration |

La validation finale doit distinguer les contrôles implémentés des contrôles
prévus et confronter chaque protection à un test automatisé.
