# API SupportOps

Utiliser le domaine d’administration pour les routes `/api/v1`. Créer
la clé dans la section Applications, puis la conserver dans le gestionnaire
de secrets du backend de l’application. La clé est liée à une seule
application. Les clés de lecture ne permettent aucune écriture.

Envoyer `Authorization: Bearer <clé>` à chaque requête. L’application
mobile ou le JavaScript navigateur appelle son propre backend avec la
session de l’utilisateur. Le backend authentifie cet utilisateur et vérifie
qu’il est propriétaire du ticket avant de faire une requête à SupportOps.

## Création et réponses

Envoyer un JSON à `POST /api/v1/tickets`, avec
`Idempotency-Key` pour identifier l’opération. Le résultat inclut
`id`, `ticketNumber`, `status`, `url`, `createdAt` et `replyToken`.
Une répétition avec la même clé et les mêmes données retourne le même jeton.

Pour `POST /api/v1/tickets/:id/messages`, envoyer le corps
`{"message":"Votre réponse"}` et l’en-tête `X-Ticket-Token: <replyToken>`.
Ce jeton est valable pour un seul ticket avec la clé qui l’a émis. Conserver
les deux valeurs côté backend. Après une rotation de clé, demander un nouveau
jeton via `POST /api/v1/tickets/:id/reply-token`. Cette opération requiert
une clé d’écriture valide pour l’application du ticket. Le jeton est
réutilisable pour plusieurs réponses et cesse de fonctionner avec l’ancienne
clé lorsqu’elle est révoquée.

Dans le portail, le jeton du formulaire est généré pour le ticket et la
session du client. L’autorisation vérifie également la propriété du ticket.

## Capacités et limites

Les routes de lecture couvrent la liste, le détail, le statut et les
messages publics. La liste accepte `status` et `page`, à partir de zéro.
Les réponses sont limitées à 50 entrées par page. Les notes et tickets
internes sont exclus.

La clé d’écriture autorise aussi la réouverture et l’ajout d’une pièce
jointe avec le champ multipart `file`. Formats acceptés : PNG, JPEG, GIF,
WebP. Taille maximale de 10 Mio par fichier. Un fichier est téléchargé
via `GET /api/v1/tickets/:id/attachments/:attachment`. La limite est de
120 requêtes par minute et par clé. Les erreurs incluent un identifiant
de requête dans `error.requestId`.

[Spécification OpenAPI 3.1](openapi.json)

Le jeton de réponse réduit les erreurs de routage et borne la réponse au
ticket. Une clé d’écriture compromise doit être révoquée immédiatement,
car son détenteur peut obtenir des jetons pour les tickets de l’application.
