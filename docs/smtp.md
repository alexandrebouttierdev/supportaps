# Configuration SMTP

Définir `SMTP_ADDRESS` avec un hôte et un port TLS implicite, généralement
465, et `SMTP_FROM` avec une adresse d'expédition nue. Pour l'authentification,
définir `SMTP_USERNAME` et `SMTP_PASSWORD_FILE`. Le certificat du serveur
doit être valide pour l'hôte configuré. Seul l'opérateur configure cette
destination. Restreindre les sorties réseau à ce serveur côté infrastructure.

`EMAIL_ENCRYPTION_KEY_FILE` désigne un fichier protégé contenant 32 octets
aléatoires encodés en Base64. Conserver cette clé séparément de SQLite.
Le worker efface le corps chiffré après envoi ou échec définitif. Une interruption
entre l'acceptation SMTP et l'écriture du résultat peut provoquer un doublon.

Configurer SPF pour autoriser le fournisseur, signer les messages avec DKIM
chez ce fournisseur et aligner ces identités sur le domaine expéditeur selon
la politique DMARC.

## Paramètres de transport et surcharges

`SMTP_TLS_MODE` accepte `implicit` (par défaut) et `starttls`. Pour STARTTLS,
un échec de négociation bloque l’envoi. `SMTP_FROM_NAME` et
`SMTP_REPLY_TO` sont facultatifs. Les emails sont composés en texte et HTML.
Depuis l’administration, un test est adressé au compte connecté et apparaît
dans la file. Les échecs définitifs des notifications de suivi peuvent être
relancés. Un lien de connexion expiré nécessite une nouvelle demande.

Pour autoriser des surcharges par application, renseigner
`SMTP_ALLOWED_OVERRIDES` dans l’environnement du service. La liste contient
des couples hôte:port séparés par des virgules. Le programme contrôle cette
liste au paramétrage et à l’envoi. Les configurations d’application, y
compris leurs mots de passe, sont chiffrées en SQLite. Le filtrage réseau
sortant doit limiter la connexion aux relais approuvés par l’exploitant.
