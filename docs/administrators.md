# Administrateurs

Le super administrateur définit les accès aux applications et peut révoquer
les sessions depuis l’administration. Le rôle administrateur gère les
applications, les clés et les tickets. L’agent accède aux tickets des
applications autorisées en lecture et en écriture. Le lecteur n’accède à
ces tickets qu’en lecture. Un compte délégué sans application affectée
dispose d’un espace de travail vide.

Depuis un terminal local, arrêter le service et charger son environnement,
puis exécuter sous son utilisateur système :

```sh
supportops account-add agent@example.org agent
supportops account-reset agent@example.org
```

La création demande un mot de passe, puis affiche le secret TOTP et les
codes de récupération dans le terminal. Remettre ces valeurs par un
canal privé. La réinitialisation conserve le facteur TOTP et invalide
toutes les sessions. Chaque compte peut modifier son mot de passe ou
fermer ses autres sessions depuis « Mon compte ».
