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

The backend currently needs TMDB credentials for the live catalog routes.

`backend/.env`

```properties
TMDB_READ_ACCESS_TOKEN=your_tmdb_read_access_token_here
TMDB_BASE_URL=https://api.themoviedb.org/3
TMDB_LANGUAGE=en-US
SERVER_PORT=8080
```

Start it from the `backend/` folder:

```powershell
cd backend
.\mvnw.cmd spring-boot:run
```

### Frontend

The frontend can use a local Vite proxy by default, so `frontend/.env` is optional.
Only create it if your backend is not running on `http://localhost:8080`.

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
