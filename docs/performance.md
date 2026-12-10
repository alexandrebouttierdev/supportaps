# Mesures de performance

Mesures dans le Cloud Linux AMD64, CPU AMD EPYC 9V74, Go 1.27.5.
Les résultats ne caractérisent pas le serveur Debian cible.

## Requête SQLite

Première page de 50 tickets, base temporaire en WAL, une connexion.
Commande `go test -run '^$' -bench BenchmarkTicketList -benchtime=300ms -benchmem ./internal/server`.

| Volume | Série | Parallèle, 2 goroutines |
| --- | ---: | ---: |
| 1 000 | 0,221 ms/op | 0,190 ms/op |
| 10 000 | 0,199 ms/op | 0,201 ms/op |
| 100 000 | 0,208 ms/op | 0,245 ms/op |

Le cas à 100 000 tickets prenait 48,6 ms en série avant la migration 005.
L’index permet de parcourir les résultats dans l’ordre demandé. Le volume
d’allocations après correction est d’environ 57,5 ko par page.

## Processus et HTTP

La seconde campagne utilise le binaire Linux AMD64 lié statiquement,
après l’ajout de l’ordonnanceur, des sauvegardes et des contrôles d’accès.

Compiler avec `CGO_CFLAGS="-O2 -g0" go build -trimpath -tags sqlite_omit_load_extension,netgo,osusergo -ldflags="-s -w -linkmode external -extldflags -static" -o bin/supportops ./cmd/supportops`,
puis exécuter `python3 scripts/measure.py bin/supportops`. Le script démarre
une base neuve, attend 5 secondes au repos et envoie 1 000 requêtes
`GET /ready`, en boucle locale et avec 8 workers.

| Mesure | Valeur |
| --- | ---: |
| Démarrage jusqu’à disponibilité | 17,611 ms |
| Binaire | 27 139 728 octets |
| RSS au démarrage et au repos | 25 044 Kio |
| RSS juste après la charge | 29 152 Kio |
| CPU au repos (échantillon de 5 s) | 0,00 % |
| CPU sous charge | 79,10 % d’un cœur |
| Débit HTTP | 3 766,4 requêtes/s |
| Latence p50 / p95 / p99 | 1,487 / 3,692 / 8,382 ms |

La charge concerne une sonde SQLite. Les uploads, la recherche, les
écritures HTTP soutenues, la croissance longue durée et la taille d’image
restent à mesurer sur les parcours représentatifs.

### Binaire natif issu de la CI

Le binaire AMD64 de la révision `34eb85d` a été retesté avec le même
protocole HTTP dans le Cloud. Temps jusqu’à disponibilité de 30,275 ms,
21 744 Kio de RSS au repos et 26 244 Kio après les requêtes. Le CPU au
repos mesuré sur 5 secondes était de 0,00 %. Le débit était de 3 489,9
requêtes/s, avec une latence p50 de 1,612 ms, p95 de 4,088 ms et p99 de
6,315 ms. Le binaire livré par le runner mesurait 27 195 960 octets.
