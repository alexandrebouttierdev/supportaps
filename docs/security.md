# Sécurité applicative

Les clés API sont aléatoires et conservées sous forme d’empreintes SHA-256.
Le jeton de réponse est lié à une clé et à un ticket avec HMAC-SHA-256.
La révocation de la clé bloque immédiatement les nouvelles requêtes qui
la présentent. Un backend disposant d’une clé d’écriture peut demander un
nouveau jeton pour un ticket de son application. Il doit appliquer sa propre
autorisation au niveau de l’utilisateur.

L’administration utilise Argon2id, des sessions à durée limitée et un
jeton CSRF. Le premier compte de production est configuré avec TOTP et des
codes de secours à usage unique. Le dernier pas TOTP utilisé est enregistré
atomiquement pour empêcher le rejeu. Les secrets TOTP sont chiffrés sur
disque. Les jetons de connexion du portail ne sont consommés qu’en POST.

Le journal d’audit ne protège pas contre un opérateur qui peut écrire
directement dans SQLite. Limiter l’accès au compte système et aux fichiers.
Voir le [modèle de menaces](threat-model.md) et le [rapport d’audit](final-audit.md)
pour les contrôles restant à vérifier.
