# GoLink — URL Shortener API

Backend de raccourcisseur d'URLs (type Bitly) développé en **Go** avec **Clean Architecture**, **SOLID**, **PostgreSQL (`pgx`)**, **Redis**, **JWT**, **Goose** et **Docker**.

## Fonctionnalités

- **Authentification** : inscription, connexion, hash `bcrypt`, tokens JWT (HS256) et gestion de propriété des liens.
- **Gestion des liens** : génération de codes courts en **Base62** (`crypto/rand`) avec gestion des collisions, codes personnalisés (avec mots réservés bloqués), expiration optionnelle (`expires_at`), redirection `302` (ou `410 Gone` si expiré), `PATCH`, `DELETE`, pagination, filtrage et tri.
- **Analytics asynchrones** : comptage atomique et historique des clics en transaction SQL, statistiques quotidiennes / hebdomadaires / mensuelles (`DATE_TRUNC`), classement des URLs les plus cliquées.
- **Cache Redis** : pattern *cache-aside*, TTL intelligent borné par `expires_at`, invalidation sur `PATCH` / `DELETE`, mode dégradé si Redis est indisponible.
- **Concurrence** : pool de workers (`goroutines` + channel bufferisé + `sync.RWMutex` + `sync/atomic`) avec arrêt propre borné par timeout.
- **Middlewares** : `RequestID`, logging structuré (`slog`), gestion d'erreurs / recovery JSON, `RateLimit` par IP et authentification JWT.
- **Déploiement** : `Dockerfile` multi-stage (image Alpine minimale non-root) et `docker-compose.yml` (API + PostgreSQL + Redis).

## Stack technique

- Go 1.26 (`gin`, `pgx/v5`, `goose/v3`, `golang-jwt/jwt/v5`, `golang.org/x/crypto`, `go-redis/v9`, `godotenv`)
- PostgreSQL 16 (requêtes SQL paramétrées, sans ORM)
- Redis 7
- Docker & Docker Compose

## Architecture

```text
golink/
├── cmd/server/main.go                 # Point d'entrée, injection de dépendances et graceful shutdown
├── internal/
│   ├── cache/                         # Adapter Redis (cache-aside, TTL, mode dégradé)
│   ├── config/                        # Lecture et validation des variables d'environnement
│   ├── database/                      # Pool pgxpool et exécution des migrations Goose
│   ├── domain/
│   │   ├── entity/                    # Entités métier (User, URL, Click)
│   │   ├── repository/                # Interfaces des repositories
│   │   └── errors.go                  # Erreurs métier
│   ├── dto/                           # Structures JSON requêtes / réponses
│   ├── handler/                       # Handlers HTTP Gin
│   ├── middleware/                    # Request ID, logging, error handling, rate limit, auth JWT
│   ├── repository/postgres/           # Implémentations PostgreSQL avec pgx
│   ├── service/                       # Logique métier et validation
│   └── worker/                        # Worker pool asynchrone pour les analytics
├── migrations/                        # Migrations SQL Goose (users, urls, clicks)
├── pkg/
│   ├── security/                      # Hash bcrypt et gestion JWT
│   └── shortcode/                     # Générateur Base62 sécurisé
├── .dockerignore
├── .env.example
├── .gitignore
├── Dockerfile
├── docker-compose.yml
├── go.mod
├── go.sum
└── README.md
```

### Principes appliqués

- **Clean Architecture & DIP** : `handler` → `service` → `domain` (interfaces). Les implémentations PostgreSQL et Redis dépendent des interfaces et non l'inverse.
- **Injection de dépendances** : toutes les dépendances sont injectées via les constructeurs `NewXxx(...)` dans `cmd/server/main.go` (aucune variable globale partagée).
- **Patterns utilisés** : Repository, Dependency Injection, Adapter (Redis et `stdlib.OpenDBFromPool` pour Goose), Worker Pool.

## Prérequis

- Go 1.26+ (pour exécution locale)
- PostgreSQL 16+ et Redis 7+ (ou simplement Docker Desktop)

## Configuration

Copiez le fichier d'exemple et adaptez les secrets :

```bash
cp .env.example .env
```

Variables principales :

| Variable | Défaut | Description |
|---|---|---|
| `APP_ENV` | `development` | `development` ou `production` |
| `APP_PORT` | `8080` | Port HTTP du serveur |
| `BASE_URL` | `http://localhost:8080` | URL de base utilisée pour construire `short_url` |
| `READ_TIMEOUT` / `WRITE_TIMEOUT` / `IDLE_TIMEOUT` / `SHUTDOWN_TIMEOUT` | `10s` / `10s` / `60s` / `10s` | Timeouts du serveur HTTP et du shutdown |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASSWORD` / `DB_NAME` / `DB_SSLMODE` | `localhost` / `5432` / — / — / — / `disable` | Connexion PostgreSQL (`DB_USER` et `DB_NAME` obligatoires) |
| `DB_MAX_CONNS` / `DB_MIN_CONNS` | `10` / `2` | Taille du pool `pgxpool` |
| `DB_MAX_CONN_LIFETIME` / `DB_MAX_CONN_IDLE_TIME` | `30m` / `5m` | Durée de vie des connexions |
| `JWT_SECRET` | *(obligatoire)* | Clé secrète JWT (minimum 32 caractères) |
| `JWT_EXPIRY` | `24h` | Durée de validité des tokens |
| `REDIS_ADDR` / `REDIS_PASSWORD` / `REDIS_DB` / `REDIS_CACHE_TTL` | `localhost:6379` / `""` / `0` / `1h` | Configuration Redis |
| `WORKER_COUNT` / `WORKER_QUEUE_SIZE` | `4` / `1024` | Taille du worker pool analytics |
| `RATE_LIMIT_REQUESTS` / `RATE_LIMIT_WINDOW` | `100` / `1m` | Limite de requêtes par IP |

> **Important :** Ne committez jamais votre fichier `.env` ni vos secrets.

## Démarrage rapide avec Docker Compose

1. Créez `.env` depuis `.env.example` et renseignez un `DB_PASSWORD` et un `JWT_SECRET` d'au moins 32 caractères.
2. Lancez la stack complète (PostgreSQL, Redis et l'API) :

```bash
docker compose up --build
```

3. Vérifiez que tout est prêt :

```bash
curl http://localhost:8080/health
```

Les migrations Goose s'exécutent automatiquement au démarrage de l'API.

Pour arrêter les conteneurs :

```bash
docker compose down
```

Pour supprimer aussi les volumes de données :

```bash
docker compose down -v
```

## Exécution locale (sans Docker)

1. Démarrez PostgreSQL et Redis, puis créez la base `golink`.
2. Configurez `.env` (avec `DB_HOST=localhost` et `REDIS_ADDR=localhost:6379`).
3. Lancez l'application :

```bash
go run ./cmd/server
```

## Endpoints API

### Health check

| Méthode | Route | Auth | Description |
|---|---|---|---|
| `GET` | `/health` | Non | Statut de l'API, PostgreSQL et Redis |

### Authentification

| Méthode | Route | Auth | Description |
|---|---|---|---|
| `POST` | `/api/auth/register` | Non | Créer un compte et recevoir un JWT |
| `POST` | `/api/auth/login` | Non | Se connecter et recevoir un JWT |

### Gestion des liens

Toutes les routes `/api/urls` nécessitent l'en-tête `Authorization: Bearer <access_token>`.

| Méthode | Route | Description |
|---|---|---|
| `POST` | `/api/urls` | Créer un lien court (`original_url`, `custom_code?`, `expires_at?`) |
| `GET` | `/api/urls` | Lister ses liens (`page`, `limit`, `search`, `expired`, `sort_by`, `sort_order`) |
| `GET` | `/api/urls/top` | URLs les plus cliquées (`limit`) |
| `GET` | `/api/urls/:id` | Détails d'un lien |
| `PATCH` | `/api/urls/:id` | Modifier un lien (`original_url?`, `custom_code?`, `expires_at?`, `clear_expiration?`) |
| `DELETE` | `/api/urls/:id` | Supprimer un lien et invalider le cache Redis |

### Analytics

| Méthode | Route | Auth | Description |
|---|---|---|---|
| `GET` | `/api/urls/:id/stats` | Oui | Total des clics + stats par jour (30j), semaine (12 sem.), mois (12 mois) |
| `GET` | `/api/urls/:id/clicks` | Oui | Historique paginé des clics (`page`, `limit`) |

### Redirection

| Méthode | Route | Auth | Description |
|---|---|---|---|
| `GET` | `/:code` | Non | Redirige (`302 Found`) vers l'URL originale (`404` introuvable, `410` expiré) |

## Exemples `curl`

```bash
# Inscription
curl -X POST http://localhost:8080/api/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"dev@example.com","password":"StrongPassword123"}'

# Création d'un lien court (remplacez TOKEN)
curl -X POST http://localhost:8080/api/urls \
  -H "Authorization: Bearer TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"original_url":"https://go.dev/doc","custom_code":"go-doc"}'

# Liste filtrée et triée
curl "http://localhost:8080/api/urls?page=1&limit=10&expired=false&sort_by=click_count&sort_order=desc" \
  -H "Authorization: Bearer TOKEN"

# Redirection
curl -i http://localhost:8080/go-doc
```

## Schéma de base de données

- **`users`** : `id` (UUID PK), `email` (UNIQUE), `password_hash`, `created_at`, `updated_at`
- **`urls`** : `id` (UUID PK), `user_id` (FK → `users.id`), `original_url`, `short_code` (UNIQUE), `click_count`, `created_at`, `updated_at`, `expires_at` (nullable)
- **`clicks`** : `id` (UUID PK), `url_id` (FK → `urls.id`), `clicked_at`

## Workflow Git

- Branches : `main` (stable) ← `develop` (intégration) ← `feature/*`
- Commits : Conventional Commits en français simple (ex. `feat: ajouter le cache Redis`, `chore: configurer Docker`).
