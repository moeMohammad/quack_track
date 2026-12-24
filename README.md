# QuackTrack

QuackTrack is a movie and TV tracking app with social features. Users can track watch progress, write reviews, build collections, follow other viewers, and browse catalog data powered by TMDB.

- **Live site:** [quacktrack.tv](https://quacktrack.tv)
- **Source:** this repository (frontend, Go API, and Postgres migrations)

## Features

- **Library** — Track movies and shows with statuses, episode progress, scores, favorites, rewatches, and completion dates
- **Reviews** — Write and vote on reviews for movies, shows, seasons, and episodes
- **Collections** — Group titles into named, ordered, public or private collections
- **Social** — Profiles, follows, feeds, posts, comments, likes, and notifications
- **Catalog** — Search, browse, and view TMDB-backed media, people, and watch-provider data
- **Recommendations** — Personalized suggestions based on watch history and follows
- **Import and export** — Import from Letterboxd, IMDb, and Trakt, and download your data as JSON
- **Calendar and install** — Private iCal feed of upcoming episodes, and an installable web app
- **Profiles** — Bio, avatar, and banner editing with object-storage media uploads
- **Moderation & admin** — Reports, warnings, suspensions, announcements, and admin dashboard tools
- **SEO** — Sitemaps, crawler snapshots, and structured data for public pages

## Architecture

This repo is a monorepo with three main parts:

| Layer | Stack | Location |
| --- | --- | --- |
| Frontend | React 19, TypeScript, Vite, TanStack Query, React Router | `frontend/` |
| Backend | Go 1.27, standard library HTTP API | `backend/` |
| Database | PostgreSQL via Supabase (migrations only; no client-side Supabase auth) | `supabase/` |

Production deployment for [quacktrack.tv](https://quacktrack.tv):

- **Frontend** — Cloudflare Pages (`frontend/functions/_middleware.js` proxies SEO assets and serves crawler HTML snapshots)
- **Backend** — Google Cloud Run
- **Database** — Supabase Postgres
- **Profile media** — Cloudflare R2
- **Email** — Resend (password reset and email verification)
- **Shared rate limiting** — Upstash Redis (required in production; in-memory fallback locally)

The frontend talks only to the Go backend over HTTP. The backend owns authentication, authorization, and all database access.

## Repository Structure

```
quack_track/
├── backend/              Go API (cmd/quacktrack, internal services, Dockerfile)
├── frontend/             React SPA (Vite, Vitest, Cloudflare Pages middleware)
├── supabase/             Local Supabase config and SQL migrations
├── scripts/              Dev helpers (npm run backend)
├── docs/                 Current subsystem specs (`docs/specs/`) and historical notes
├── ops/db-backup/        Nightly Cloud Run Job Postgres backup, restore, and alert scripts
├── cloudbuild.yaml       Cloud Run deploy pipeline
└── .github/workflows/    CI (path-filtered frontend lint/test/build, backend race test/build)
```

`docs/specs/` holds authoritative current-state subsystem specifications. `docs/superpowers/` and `docs/design-reference/` are older design and planning notes — treat the live code and `docs/specs/` as the source of truth if they disagree.

## Prerequisites

- Go 1.27
- Node.js 22.12+ or 24+ (CI uses Node 24)
- Docker Desktop, OrbStack, or another Docker-compatible runtime
- Supabase CLI, or run CLI commands through `npx supabase`

Optional for full local functionality:

- [TMDB](https://www.themoviedb.org/settings/api) read access token (catalog routes)
- Resend API key (password reset and email verification emails)
- S3-compatible object storage credentials (profile avatar/banner uploads)

## Local Setup

### 1. Environment files

Copy the development examples:

```bash
cp backend/.env.development.example backend/.env
cp frontend/.env.development.example frontend/.env
```

Production templates (placeholders only; do not put real secrets in git):

- `backend/.env.production.example`
- `frontend/.env.production.example`

Plain `.env.example` files exist for tools that expect that filename.

### 2. Start local Supabase

Schema migrations live in `supabase/migrations/`. Start Docker first, then from the repo root:

```bash
npx supabase start
```

Local Postgres URL used by the backend:

```properties
DATABASE_URL=postgres://postgres:postgres@localhost:54322/postgres?sslmode=disable
```

Useful commands:

```bash
npx supabase status
npx supabase db reset   # wipe local data and reapply all migrations
npx supabase stop
```

### 3. Start the backend

From the repo root:

```bash
npm run backend
```

`npm run go` is an alias for the same runner. The server listens on port `8080` by default.

Minimum local backend config in `backend/.env`:

```properties
DATABASE_URL=postgres://postgres:postgres@localhost:54322/postgres?sslmode=disable
SERVER_PORT=8080
APP_AUTH_PASSWORD_PEPPER=replace_with_a_long_random_local_dev_secret
TMDB_READ_ACCESS_TOKEN=your_tmdb_read_access_token_here
APP_CORS_ALLOWED_ORIGINS=http://localhost:5173,http://127.0.0.1:5173
```

See `backend/.env.development.example` for auth, CSRF, rate limiting, email, object storage, recommendations, moderation, and SEO settings.

### 4. Start the frontend

```bash
cd frontend
npm install
npm run dev
```

Minimum local frontend config in `frontend/.env`:

```properties
VITE_API_BASE_URL=http://localhost:8080
VITE_PUBLIC_SITE_URL=http://localhost:5173
```

The Vite dev server runs on `http://localhost:5173` by default. The backend allows common local Vite origins out of the box; override `APP_CORS_ALLOWED_ORIGINS` if you use a different port.

## Authentication

QuackTrack uses backend-owned session auth in the Go API:

- Email and profile data live in `public.users`
- Password hashes live in `private.user_credentials`
- Browser sessions live in `private.user_sessions`
- Password reset and email verification tokens are stored as hashes only
- The frontend sends credentials on requests so the browser can use HTTP-only session cookies
- CSRF protection is enabled for mutating requests

Email flows (password reset, verification) are sent through Resend when configured.

## Database Schema

All schema changes belong in `supabase/migrations/`. Apply them locally with `npx supabase db reset` or through your Supabase project in production.

No Supabase client auth keys are required for this architecture. Keep the Supabase Data API disabled or restricted for app tables; the Go backend is the only data path.

For a hosted Postgres database, set `DATABASE_URL` to a direct connection with SSL:

```properties
DATABASE_URL=postgresql://postgres:<url_encoded_password>@db.<project-ref>.supabase.co:5432/postgres?sslmode=require
```

## Testing and CI

Frontend (from `frontend/`):

```bash
npm run lint
npm test
npm run build
```

Backend (from `backend/`):

```bash
go test -race ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/quacktrack ./cmd/quacktrack
```

GitHub Actions runs the suites whose files changed on pull requests and pushes to `main` (see `.github/workflows/ci.yml`).

## Production Deployment

This section describes how [quacktrack.tv](https://quacktrack.tv) is deployed. Forks should use their own hosts, secrets, and project IDs.

### Backend (Cloud Run)

`cloudbuild.yaml` builds `backend/Dockerfile`, pushes to Artifact Registry, and deploys to Cloud Run.

Secrets belong in Google Secret Manager (or the equivalent for your host), not in git. Typical secret names:

- `supabase-db-url`
- `tmdb-api-key`
- `app-auth-password-pepper`
- `resend-api-key`
- `upstash-redis-url`
- `profile-media-r2-access-key-id`
- `profile-media-r2-secret-access-key`

Production enables `APP_REDIS_ENABLED=true` so rate limits are consistent across Cloud Run instances. Locally, leave `APP_REDIS_ENABLED=false` to use the in-memory fallback.

See `backend/.env.production.example` for the full production environment shape.

### Frontend (Cloudflare Pages)

Build the frontend with production env vars, then deploy the `frontend/dist` output. The Pages middleware in `frontend/functions/_middleware.js`:

- Adds security headers to every HTML response
- Proxies `robots.txt` and sitemap XML to the backend
- Renders HTML snapshots for search-engine crawlers on public routes

Set `SEO_BACKEND_ORIGIN` in the Pages environment if the API host differs from the default.

## Contributing

Issues and pull requests are welcome.

1. Fork the repo and create a branch from `main`.
2. Use the local setup above.
3. Keep changes focused. Frontend work should still pass `npm run lint`, `npm test`, and `npm run build` in `frontend/`. Backend work should still pass `go test ./...` in `backend/`.
4. Open a PR against `main`. CI must pass before merge.

Please do not open issues or PRs that ask for help bypassing authentication, rate limits, or moderation.

## Security

If you find a vulnerability, please **do not** open a public GitHub issue.

Email [support@quacktrack.tv](mailto:support@quacktrack.tv) with steps to reproduce. See [SECURITY.md](SECURITY.md) for details.

## License

This project is licensed under the [MIT License](LICENSE).

## Catalog Attribution

QuackTrack uses [TMDB](https://www.themoviedb.org/) for movie and TV metadata and images. It is not endorsed, certified, or otherwise approved by TMDB. User-created library entries, progress, posts, reviews, comments, collections, follows, votes, and profile content are QuackTrack data.
