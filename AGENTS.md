# Règles de développement

Conserver le monolithe Go, Gin, GORM, SQLite, Go HTML Templates, HTMX et
Tailwind. Node.js sert uniquement à la compilation et aux tests. Les noms
du code restent en anglais, les commentaires, l'interface et les guides
sont en français. Préférer les migrations SQL versionnées et les
transactions courtes.

Contrôler le périmètre applicatif à chaque accès, ne jamais journaliser de
secrets, et conserver les notes internes hors des projections publiques.
Exécuter gofmt, go vet, go test et go test -race avant de livrer. Mesurer
les coûts mémoire et CPU avant d'augmenter le nombre de workers ou
d'introduire une dépendance lourde.

## Gestion Git

Travailler directement sur la branche `dev`. Ne pas créer de nouvelle branche pour les modifications courantes.
