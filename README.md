# IT05 Queue Tickets

IT05 is the default page in this Angular and Go application. It issues queue
tickets, displays the latest number and its issue time, and lets the operator
reset the queue.

## Run locally

You’ll need Go 1.24.5 or newer, a C compiler on your PATH with CGO enabled, and
npm with Node.js 20.19+ (20.x), 22.12+ (22.x), or 24+.

### 1. Start the API

Run these commands from the repository root.

```sh
cd backend
go run ./cmd/api
```

The Go API listens on `http://localhost:8080` and creates or opens
`backend/db/app.db`. Keep this terminal running.

### 2. Start the web app

Open a second terminal at the repository root.

```sh
cd frontend
npm install
npm run start
```

Open [http://localhost:4200](http://localhost:4200/). The home page redirects to
[IT05 at /it05](http://localhost:4200/it05).

## Use IT05

- **รับบัตรคิว** issues the next ticket. **บัตรคิวล่าสุด** shows the number and its
  saved issue time in `Asia/Bangkok`, including after a refresh.
- **ล้างคิว** opens a confirmation dialog. **ยืนยันล้างคิว** resets the queue to
  `00`. The next ticket is `A0`.
- The sun or moon button in the top-right corner toggles the theme. The browser
  remembers the selected theme. On narrow screens, the queue display sits below
  the controls.

Tickets progress from `A0` to `Z9`, including `A9` → `B0`. Once the queue reaches
`Z9`, new tickets require a reset. SQLite retains the current ticket and its
issue time across backend restarts. A shared mutex and SQLite transactions
serialize issuing and resetting within a single backend process.

## Verify IT05

Run the API tests from `backend`.

```sh
go test ./internal/handlers -run '^TestQueue' -count=1 -v
```

The tests use temporary SQLite databases. They cover ticket progression,
persistence, database errors, two rounds of 100 concurrent ticket requests,
and simultaneous issue and reset requests.

Run the production build from `frontend`.

```sh
npm run build
```

See the [verification results and screenshots](docs/it05/verification.md).

## IT07 QR Product Codes

Open [IT07 at /it07](http://localhost:4200/it07) to add product codes, display
their QR codes, or delete codes with confirmation. Product codes use 30
uppercase English letters or digits, displayed as
`xxxxx-xxxxx-xxxxx-xxxxx-xxxxx-xxxxx`. The app rejects duplicates.
