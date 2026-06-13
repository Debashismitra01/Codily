Frontend: Next.js app for Codily

See the top-level [README](../README.md) for the polished product overview, architecture summary, and showcase asset links.

Codily is the productized job operations frontend for a polished async control plane. It is designed as a premium command center with a dashboard-first UI, SDK showcase, and polished job submission and detail flows.

Quick start:

```bash
cd frontend
npm install
npm run dev
```

By default the frontend talks to `http://localhost:55221` (set `NEXT_PUBLIC_API_URL` to change).

Features:

- Dashboard-style operations view with health, metrics, and activity timeline
- Job submission form with richer states and result presentation
- Job detail view with requeue action and structured payload display
- SDK showcase for Node.js, Go, Python, and Java backend teams
- Tenant switcher in the app shell for centralized multitenant hosting
- Header-based tenant and role scoping on all API requests

Routes:

- `/` dashboard
- `/submit` job submission
- `/jobs/[id]` job detail
- `/sdk` backend SDK showcase
- `/admin` operator console for multitenant hosting

Multitenant defaults:

- tenant: `demo`
- role: `owner`
