# QuackTrack

Monorepo scaffold for the QuackTrack application with a React + TypeScript + Vite frontend in `frontend/` and a Spring Boot + Maven backend in `backend/`.

## Local Setup

### Prerequisites

- Java 25
- Node.js 20+

### Environment Files

Create these files from the examples:

- `backend/.env`
- `frontend/.env`

### Backend

The backend needs direct Postgres credentials for your Supabase database, the cookie/session auth settings, Cloudflare R2 credentials for profile uploads, and TMDB credentials for the live catalog routes.
Password reset emails are sent through Resend.

`backend/.env`

```properties
SPRING_DATASOURCE_URL=jdbc:postgresql://db.your-supabase-project.supabase.co:5432/postgres?sslmode=require
SPRING_DATASOURCE_USERNAME=your_supabase_db_username
SPRING_DATASOURCE_PASSWORD=your_supabase_db_password
APP_AUTH_COOKIE_NAME=qt_session
APP_AUTH_COOKIE_DOMAIN=
APP_AUTH_COOKIE_SECURE=false
APP_AUTH_COOKIE_SAME_SITE=Lax
APP_AUTH_SESSION_DAYS=14
APP_AUTH_PASSWORD_PEPPER=replace_with_a_long_random_secret
APP_PASSWORD_RESET_FRONTEND_BASE_URL=http://localhost:5173
APP_PASSWORD_RESET_TOKEN_MINUTES=30
RESEND_API_KEY=your_resend_api_key
RESEND_FROM_EMAIL=QuackTrack <noreply@example.com>
PROFILE_MEDIA_R2_ENDPOINT=https://your-account-id.r2.cloudflarestorage.com
PROFILE_MEDIA_R2_REGION=auto
PROFILE_MEDIA_R2_BUCKET=quack-track-media
PROFILE_MEDIA_R2_ACCESS_KEY_ID=your_r2_access_key_id
PROFILE_MEDIA_R2_SECRET_ACCESS_KEY=your_r2_secret_access_key
PROFILE_MEDIA_PUBLIC_BASE_URL=https://cdn.example.com
PROFILE_MEDIA_UPLOAD_EXPIRY_SECONDS=600
PROFILE_MEDIA_AVATAR_MAX_BYTES=2097152
PROFILE_MEDIA_BANNER_MAX_BYTES=5242880
TMDB_READ_ACCESS_TOKEN=your_tmdb_read_access_token_here
TMDB_BASE_URL=https://api.themoviedb.org/3
TMDB_LANGUAGE=en-US
SERVER_PORT=8080
APP_CORS_ALLOWED_ORIGINS=http://localhost:5173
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

The QuackTrack database schema lives in `supabase/migrations/`:

- `20260419_initial_social_schema.sql`
- `20260419_harden_functions_and_indexes.sql`
- `20260419_backend_owned_auth_live_fix.sql`

For backend access, copy the Postgres connection string, username, and password from Supabase Dashboard -> Connect for your own project. No Supabase client auth keys are required for the app architecture in this repo.
