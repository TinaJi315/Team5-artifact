# Team5 (local prototype)

A small online PC shop with two separate sections that never share data:

- **New PCs.** A product (the Spark) is built from a parts list. Staff keep a parts stock with suppliers, supplier prices and purchase orders. A customer places an order; the parts are reserved, and the order says "waiting on parts" until they are in stock. Staff move it through building, shipped and delivered.
- **Used PCs (consignment).** Sellers apply to consign a PC. Staff accept it for intake, receive it, test it (test sheet, photos, screenshots), propose a price, and the seller accepts, counters once, or declines. Listed PCs show only what staff tested, never the seller's own claims. Buyers can browse, open a buy ticket ("this CPU or better, this GPU or better, up to this price") and are notified when a listing matches, then order. A 30-day guarantee covers not-as-described returns; the seller payout is recorded after the guarantee ends and no return is open.

Also included:

- **Support forum**: anyone can read it; anyone signed in can post and reply. Categories: tech, warranty, order and consignment; a thread can link one of your own orders or consignments (staff only see the link); staff mark a thread contacted, then solved with the reply that holds the fix.
- **Staff dashboard** for stock, suppliers, purchase orders, products and the parts list, shop orders, the consignment pipeline, used orders and returns, payouts, the CPU/GPU list, and (admins only) users, roles and settings.
- **In-app notifications only.** There are no emails.
- **Roles:** `user`, `staff` (dashboard), `admin` (staff plus users, roles and settings).

Money is whole cents in CAD. The store name comes from the `store_name` setting.

## Layout

```
backend/    Go API (module pcstore): cmd/pcstore, internal/server (handlers, migrations, seed)
frontend/   Next.js site
```

## Run the demo

You need:

- **Go 1.27+** — https://go.dev/dl/
- **Node.js 20.9+** — https://nodejs.org/
- **Docker Desktop** (for the database) — https://www.docker.com/. Already have Postgres? See "Use your own Postgres" below.

Then, from the project folder:

```sh
./demo.sh
```

The first run starts Postgres in Docker, builds the API, loads the demo data and installs the website packages (a minute or two). Later runs start in a few seconds.

Open **http://localhost:3001**. The demo logins (admin, staff, buyer, seller) are in `backend/seed-accounts.md`, created on the first run with random passwords for your copy only.

Stop with Ctrl+C. Your demo data is kept between runs. To start over with fresh demo data:

```sh
./demo.sh reset
```

Ports already in use? `API_PORT=8091 WEB_PORT=3002 ./demo.sh`.

On Windows, run it from WSL or Git Bash.

### Use your own Postgres

Create an empty database and point `DATABASE_URL` at it; `demo.sh` then skips Docker:

```sh
createdb pcstore
DATABASE_URL='postgres:///pcstore' ./demo.sh
```

### Run the parts by hand

```sh
cd backend
go build -o bin/pcstore ./cmd/pcstore
./bin/pcstore seed        # demo data, only on an empty database
./bin/pcstore             # API on http://127.0.0.1:8090 (applies migrations, syncs the CPU/GPU list)

cd ../frontend
npm ci && npm run dev     # site on http://localhost:3001
```

Other commands:

```sh
./bin/pcstore make-admin you@example.com   # give an existing account the admin role
go test ./...                              # needs an empty pcstore_test database (see TEST_DATABASE_URL)
```

Tests wipe and rebuild the `pcstore_test` database. They never touch `pcstore`. With the Docker database:
`docker compose exec db createdb -U pcstore pcstore_test` and
`TEST_DATABASE_URL='postgres://pcstore:pcstore@127.0.0.1:55432/pcstore_test?sslmode=disable' go test ./...`.

## Environment

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | `postgres:///pcstore` | Main database (local Postgres socket, or localhost) |
| `TEST_DATABASE_URL` | `postgres:///pcstore_test` | Database the tests wipe and use |
| `TRACKER_DATABASE_URL` | empty (not used) | Optional price tracker, opened read-only. Without it the GPU list comes from a built-in table |
| `ADDR` | `127.0.0.1:8090` | API listen address |
| `PUBLIC_URL` | `http://localhost:3001` | Where the site is served; state-changing requests from other origins are refused |
| `UPLOAD_DIR` | `uploads` | Where uploaded photos are stored |
| `SECURE_COOKIES` | unset | Set to `1` to mark the session cookie Secure (needs https) |
| `API_URL` (website) | `http://127.0.0.1:8090` | Where the website forwards `/api` and `/uploads` |

## Seed data and logins

`./bin/pcstore seed` creates demo data on an empty database: four accounts (`admin@`, `staff@`, `buyer@`, `seller@pcstore.test`), the Spark with its parts list, 16 parts (some low), 2 suppliers with prices, purchase orders in draft, ordered (partly received) and received, consignments in every status, 2 buy tickets (one with a match), used orders (placed, delivered, delivered 40 days ago and payable, return requested, payout recorded), new-PC orders (placed and waiting on parts, building, shipped) and 4 support threads, one solved. Photos are plain coloured squares.

Passwords are random and are written once to `backend/seed-accounts.md` (git-ignored, run the seed from `backend/`), so every copy of the project gets its own. Nothing else prints or stores them. Seeding again on a non-empty database is refused.

## Placeholders

These are stand-ins to be decided, not final business rules:

- Consignment fee: 15% (setting `fee_percent`, frozen on each listing when it goes live)
- Used guarantee: 30 days (setting `used_guarantee_days`)
- New-PC warranty: 24 months
- Build time: 7 days
- Spark: parts list (Core i3-14100F with its boxed cooler, PNY RTX 5060 8GB, 16 GB DDR4, Kingston NV3 1 TB, ASRock B760M Pro-A/D4, Corsair CX650M, Lian Li A3-mATX; the same build as the home-page video), price $983.00, and the CPU tier-list scores (a rough draft; staff can edit them on the dashboard)

## Not done

- Payments of any kind (no card processing; "place order" just creates the order, and payouts are only recorded)
- Emails (notifications are in-app only)
- Shipping labels and carrier integration (tracking numbers are typed in by staff)
- Deployment (runs locally only; no production build, hosting, backups or HTTPS setup)
