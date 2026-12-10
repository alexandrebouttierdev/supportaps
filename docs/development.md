# Développement

Installer la version Go indiquée dans `go.mod`, un compilateur C et Node
24 pour les ressources et les tests. `make assets` utilise le verrou npm.
`make dev` utilise l’administration `localhost:3000` par défaut. Créer le
premier compte avec `APP_ENV=development go run ./cmd/supportops bootstrap
admin@example.org` lorsque le service est arrêté.

Valider un changement avec `make lint test` puis `make test-race`.
Régénérer les ressources embarquées lorsque des templates évoluent. Installer
Chromium avec `npm exec -- playwright install chromium` puis exécuter
`make test-e2e`. `PLAYWRIGHT_CHROMIUM_PATH` permet d’utiliser un Chromium
déjà présent.
