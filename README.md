# Jayarasa

Jayarasa is a Sri Lankan storefront with a React frontend and a Go API.

| Folder | Contains |
| --- | --- |
| [`backend/`](backend/) | Go/Gin API, PostgreSQL migrations, and integration tests. See the [backend guide](backend/README.md). |
| [`frontend/`](frontend/) | React/Vite storefront, customer accounts and checkout, and worker/admin tools. |

## Run locally

1. **Configure the API.** Your existing backend `.env` is now at `backend/.env`. If it doesn't exist, copy [`backend/.env.example`](backend/.env.example) to `backend/.env` and fill in the database and Supabase settings. For a fresh database, apply the [backend migrations](backend/README.md#run-locally).
2. **Configure frontend sign-in.** Copy [`frontend/.env.example`](frontend/.env.example) to `frontend/.env`. Set `VITE_SUPABASE_URL` and `VITE_SUPABASE_PUBLISHABLE_KEY` to the same project URL and publishable key used by the API. Add `http://localhost:5173/account` to the Supabase Auth redirect allowlist for email confirmation. `JAYARASA_API_TARGET` only needs changing if the API uses a different port or host.
3. **Start both apps** from the project folder, in separate PowerShell terminals:

   **Terminal 1 — Backend (Go 1.26+)**

   ```powershell
   cd backend
   go run .
   ```

   **Terminal 2 — Frontend (Node.js 22.12+)**

   ```powershell
   cd frontend
   npm ci
   npm run dev
   ```

4. Open [http://localhost:5173](http://localhost:5173). The storefront reads live products from the Go API. If the catalog is empty, it shows clearly labeled preview items. Sign in with a customer account to shop or a [staff account](backend/README.md#accounts-and-roles) to open the dashboard.

## Build the frontend

Run `npm run build` from `frontend/`. Serve the generated `frontend/dist/` over HTTPS, route `/api` to the Go backend, and serve `index.html` for frontend routes such as `/account` and `/staff`.
