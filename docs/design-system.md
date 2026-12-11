# Interface Graphite & Indigo

L’interface privilégie la lisibilité et la densité de travail, sans effets décoratifs ni dépendances supplémentaires. La maquette est adaptée à une console réelle : une bande de quatre indicateurs, une file prioritaire et des panneaux d’information secondaires, plutôt qu’une accumulation de cartes.

## Mise en œuvre

La feuille source autonome `web/static/premium.css` complète `web/static/app.css` (générée par Tailwind). Elle est embarquée dans Go et chargée localement. Les composants partagés restent les Go HTML Templates. Les thèmes reprennent les tokens existants, et le portail conserve sa feuille de branding chargée après les styles de base.

La navigation et les actions sensibles restent soumises aux permissions serveur. Aucun secret, donnée fictive ou bibliothèque distante n’est ajouté à la production.

## Vérification

Exécuter `make assets`, `make lint`, `make test`, `make test-race` et `make test-e2e`. Vérifier les écrans de tickets, les applications, les états vides et les deux thèmes à 390 et 1440 pixels. La fidélité visuelle doit être validée sur une instance locale avant fusion.
