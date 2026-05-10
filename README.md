# QuackTrack

Monorepo scaffold for the QuackTrack application with a React + TypeScript + Vite frontend in `frontend/` and a Spring Boot + Maven backend in `backend/`.

## Local Setup

### Prerequisites

- Java 25
- Node.js 20+
- Docker Desktop, OrbStack, or another Docker-compatible runtime
- Supabase CLI, or run CLI commands through `npx supabase`

### Environment Files

For local development, create these files from the development examples:

```bash
cp backend/.env.development.example backend/.env
cp frontend/.env.development.example frontend/.env
```

For production, use these templates in your deployment host:

- `backend/.env.production.example`
- `frontend/.env.production.example`

The plain `.env.example` files are local-development defaults for tools that expect that conventional filename.

### Local Supabase DB

The local Supabase project is configured in `supabase/config.toml`, and schema migrations live in `supabase/migrations/`.

Start Docker or OrbStack first, then start the Supabase stack from the repo root:

```bash
npx supabase start
```

The local database connection used by `backend/.env.development.example` is:

```properties
SPRING_DATASOURCE_URL=jdbc:postgresql://localhost:54322/postgres?sslmode=disable
SPRING_DATASOURCE_USERNAME=postgres
SPRING_DATASOURCE_PASSWORD=postgres
```

Useful local Supabase commands:

```bash
npx supabase status
npx supabase db reset
npx supabase stop
```

`npx supabase db reset` wipes local data and reapplies every migration in `supabase/migrations/`.

### Backend

The backend needs direct Postgres credentials, cookie/session auth settings, optional Cloudflare R2 credentials for profile uploads, and TMDB credentials for the live catalog routes.
Password reset emails are sent through Resend when those credentials are configured.

`backend/.env`

```properties
SPRING_DATASOURCE_URL=jdbc:postgresql://localhost:54322/postgres?sslmode=disable
SPRING_DATASOURCE_USERNAME=postgres
SPRING_DATASOURCE_PASSWORD=postgres
APP_AUTH_COOKIE_NAME=qt_session
APP_AUTH_COOKIE_DOMAIN=
APP_AUTH_COOKIE_SECURE=false
APP_AUTH_COOKIE_SAME_SITE=Lax
APP_AUTH_SESSION_DAYS=14
APP_AUTH_PASSWORD_PEPPER=replace_with_a_long_random_local_dev_secret
APP_CSRF_ENABLED=true
APP_CSRF_COOKIE_NAME=qt_csrf
APP_CSRF_HEADER_NAME=X-XSRF-TOKEN
APP_CSRF_COOKIE_SECURE=false
APP_CSRF_COOKIE_SAME_SITE=Lax
APP_RATE_LIMIT_ENABLED=true
APP_TRUST_FORWARDED_HEADERS=false
APP_HSTS_ENABLED=false
APP_PASSWORD_RESET_FRONTEND_BASE_URL=http://localhost:5173
APP_PASSWORD_RESET_TOKEN_MINUTES=30
RESEND_API_KEY=
RESEND_FROM_EMAIL=
PROFILE_MEDIA_R2_ENDPOINT=
PROFILE_MEDIA_R2_REGION=auto
PROFILE_MEDIA_R2_BUCKET=
PROFILE_MEDIA_R2_ACCESS_KEY_ID=
PROFILE_MEDIA_R2_SECRET_ACCESS_KEY=
PROFILE_MEDIA_PUBLIC_BASE_URL=
PROFILE_MEDIA_UPLOAD_EXPIRY_SECONDS=600
PROFILE_MEDIA_AVATAR_MAX_BYTES=2097152
PROFILE_MEDIA_BANNER_MAX_BYTES=5242880
TMDB_READ_ACCESS_TOKEN=your_tmdb_read_access_token_here
TMDB_BASE_URL=https://api.themoviedb.org/3
TMDB_LANGUAGE=en-US
SERVER_PORT=8080
APP_CORS_ALLOWED_ORIGINS=http://localhost:5173,http://127.0.0.1:5173
```

Start it from the repo root:

```powershell
npm run backend
```

### Authentication Model

QuackTrack uses backend-owned auth in Spring Boot.

- Email and profile data live in `public.users`
- Password hashes live in `private.user_credentials`
- Browser sessions live in `private.user_sessions`
- Password reset tokens live in `private.password_reset_tokens` as hashes only
- The frontend talks only to the backend API with HTTP-only cookies
- Cloudflare R2 stores public profile avatars and banners

For local frontend development, the only environment value needed is:

```properties
VITE_API_BASE_URL=http://localhost:8080
```

When the frontend calls the backend directly on another port, the backend also needs to allow that browser origin. By default the app allows common local Vite origins (`http://localhost:5173`, `http://127.0.0.1:5173`, `http://localhost:4173`, and `http://127.0.0.1:4173`). Override `APP_CORS_ALLOWED_ORIGINS` in `backend/.env` if you use a different frontend origin.

### Frontend

The frontend talks only to the backend API and includes credentials on requests so the browser can send the session cookie.

`frontend/.env`

```properties
VITE_API_BASE_URL=http://localhost:8080
```

Start it from the `frontend/` folder:

```powershell
cd frontend
npm install
npm run dev
```

## Supabase Schema

The QuackTrack database schema lives in `supabase/migrations/`. No Supabase client auth keys are required for the app architecture in this repo because the frontend only talks to the Spring backend.

For production backend access, use the Supavisor session pooler from Supabase Dashboard -> Connect, but do not connect as `postgres`. The hardening migration creates a NOLOGIN `quacktrack_app` group role; create a secret LOGIN role and grant it:

```sql
create role quacktrack_backend login password '<long_random_secret>';
grant quacktrack_app to quacktrack_backend;
```

Then set `SPRING_DATASOURCE_USERNAME=quacktrack_backend.<project_ref>` and the matching password in production.

The app does not require Supabase Data API access. Keep using the Spring backend as the only data path and disable/avoid exposing the Supabase Data API for app tables in the Supabase project settings when available.

If the backend is deployed to Cloud Run with the current in-memory rate limiter, cap the service to one instance for globally consistent limits:

```bash
gcloud run services update <service> --max-instances=1
```

Before raising Cloud Run above one instance, move rate limiting to Redis, Valkey, or another shared store.
