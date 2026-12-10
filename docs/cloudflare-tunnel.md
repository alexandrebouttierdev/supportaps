# Cloudflare Tunnel

Déclarer un hostname public par portail et un hostname dédié à
l’administration. Chaque route du tunnel cible le même listener HTTP local
de SupportOps. Préserver le Host public correspondant à la route.
Éviter un remplacement global de `httpHostHeader`, qui ferait perdre la
séparation entre les portails.

Créer les domaines correspondants dans SupportOps. Appliquer si besoin
Cloudflare Access au seul domaine d’administration et vérifier la
compatibilité de ses règles avec les appels serveur à serveur vers l’API.
Maintenir la validation TLS côté client et ne pas rendre le listener
HTTP directement joignable depuis Internet.
