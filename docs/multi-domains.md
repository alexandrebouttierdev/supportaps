# Domaines multiples

Faire pointer les domaines publics et le domaine d’administration vers
le reverse proxy. Terminer TLS au proxy et transmettre le Host d’origine.
Créer chaque application dans l’administration avec un domaine principal.
Ajouter ensuite les domaines secondaires, sans redémarrage de SupportOps.

Le domaine d’administration est réservé. Les routes API et d’administration
l’exigent. Les portails résolvent le Host dans la base. Les liens de ticket
utilisent le domaine principal enregistré, les liens d’authentification
utilisent le domaine enregistré sur lequel la connexion a commencé.

Les en-têtes `X-Forwarded-Host` et `X-Forwarded-For` ne déterminent aucun
accès. Configurer le proxy pour refuser les noms inconnus et empêcher
l’accès public direct au port HTTP.
