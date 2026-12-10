# Dépannage

| Symptôme | Vérification |
| --- | --- |
| Portail introuvable | Vérifier le Host envoyé par le reverse proxy et le domaine dans l’application. |
| Application désactivée | Vérifier son statut. Sortir de l’archive avant de la réactiver. |
| Lien de connexion expiré | Demander un nouveau lien sur le même domaine et consulter les échecs de notification. |
| Jeton de réponse refusé | Vérifier le ticket, la clé qui a émis le jeton et sa révocation éventuelle. |
| Base verrouillée | Arrêter l’instance active avant les commandes administratives locales. Garder le fichier de verrou en place. |
| Email en échec | Vérifier le mode TLS, le certificat, les droits du compte SMTP et la destination autorisée. |
| Instance indisponible après mise à jour | Consulter le journal systemd et restaurer l’emplacement sauvegardé avant de redémarrer. |
