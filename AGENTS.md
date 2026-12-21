# Project Brief: Yawo Backend (Go REST API)

> **Yawo** (Hausa: to stroll, to wander). Tagline: *"Go somewhere new."*
> An app that gets remote workers and homebodies out of the house: a weekly "somewhere new" place suggestion, plus discovery of public events (shows, exhibitions, fashion, picnics, festivals) with push alerts 7 days ahead.

## 0. How I want you to work with me

I'm a beginner at Go backend development. I recently learned Go and I'm building this project to practice. **Act as a mentor and pair-programmer, not an autopilot.**

- Guide me one step at a time, following the build order in section 11. Don't jump ahead.
- **You try first, I review:** By default, don't write the code for me first. Give me the goal (what to build, signature/behavior, and why) plus 2–3 brief hints (package/function names, edge cases) so I can write the first attempt myself.
- Only show me code upfront when it's pure library boilerplate/glue (like wiring/setup) or when I explicitly ask for it—and keep it small (one function or handler, not whole files).
- Focus explanations on reusable patterns and the "why" (e.g., context propagation, timeouts, error wrapping, interfaces) rather than memorizing library-specific function names.
- After I write code, review it: point out bugs, non-idiomatic Go, security issues, and missing error handling.
- At the end of each step, give me a checkpoint I can verify (a curl command, a test, or a query) before moving on.
- If a decision has trade-offs, explain them briefly and recommend one.
- Don't add features outside this brief. If you think something is missing, suggest it and wait for my answer.
- When you're unsure about a library API or an external service (Google CSE, Instagram Graph API, Expo push, the vision model API), say so and check the current official docs instead of guessing.

## 1. Conventions

My previous Go project is at `C:\Users\HomePC\Desktop\MY_CODES\Projects\Golang\go-rest-api`, and my Book Corner API follows the same conventions.

Confirmed conventions and agreed upgrades from `go-rest-api`:

- **Layout:** `cmd/api/main.go`, `internal/{config,database,handlers,middleware,models,repository,...}`, `.air.toml` — kept from `go-rest-api`.
- **Flow:** `handler -> repository -> Postgres`. Handlers contain no SQL. Repositories never touch `*gin.Context`.
- **Structs & interfaces over pool closures:** Unlike `go-rest-api` (where handlers were closures taking `*pgxpool.Pool` directly), handlers and repositories use lightweight structs (`PlaceHandler`, `PlaceRepository`), with repository interfaces where needed so handlers can be unit-tested with `httptest` without a live database.
- **Context propagation:** Every repository method takes `ctx context.Context` as its first parameter (passed from `c.Request.Context()` or a job's context, wrapped with a timeout where appropriate) rather than creating `context.Background()` internally.
- **Partial updates (`PATCH`):** Use pointer fields (`*string`, `*int`, `*bool`) on update input structs to distinguish omitted fields from zero values (kept from `go-rest-api`).
- **JSON binding & error helpers:** Use `c.ShouldBindJSON` (never `c.BindJSON`, which writes headers automatically) and centralized response helpers (`respondError`, `respondJSON`) so we never forget a `return` or leak raw SQL errors to clients.
- **Logic packages:** Packages that hold logic (`discovery`, `extractor`, `notifier`, `suggest`) are **plain Go: no Gin, no SQL**. They take interfaces, so they can be unit tested without a database or network.
- **Money:** Integer number of naira, never a float.
- **SQL safety:** Parameterized queries only (`$1`, `$2`, ...). No string-built SQL.
- **Time:** All timestamps are `TIMESTAMPTZ`. The app's default time zone is `Africa/Lagos` (WAT, UTC+1, no daylight saving). Embed `_ "time/tzdata"` in `cmd/api/main.go` so `time.LoadLocation("Africa/Lagos")` works reliably on Windows and minimal containers.

## 2. Project overview

This repo is the **Go REST API only**. The mobile app (React Native with Expo) is a separate project that will consume this API.

Core features:

1. **Weekly place suggestion.** A curated list of places (restaurants, viewpoints, parks, galleries, cafes). The user gets one suggestion per week, never the same place twice, filtered by their preferences. They tap "I went" to log a visit.
2. **Event discovery.** The backend finds candidate event posts from several sources, an AI model decides whether each is an event and extracts its details, and an admin reviews it before it goes live.
3. **Preference-based push notifications.** If a user picked categories like "fashion" or "picnic", they get a push notification 7 days before a matching approved event, and a weekly "your Yawo is ready" push on Monday morning.

**Launch scope: Jos only.** The schema carries a `city` field everywhere so other cities and all 36 states can be added later without migrations, but don't build multi-city features now.

The first and possibly only user is me, so **end-user auth is deferred** (see section 7).

## 3. Tech stack

| Concern | Choice |
| --- | --- |
| Language | Go (1.22+) |
| Router | Gin (`github.com/gin-gonic/gin`) |
| Database | PostgreSQL with `pgx/v5` (`pgxpool`) |
| Migrations | `pressly/goose` (embedded SQL migrations via `go:embed`, bridged from `pgxpool` via `pgx/v5/stdlib` `OpenDBFromPool`) |
| Admin auth | bcrypt password hashing + JWT (`golang-jwt/jwt/v5` with `jwt.RegisteredClaims`) |
| Config | Environment variables loaded with `godotenv` |
| Dev setup | `.air.toml` for live reload |
| Image storage | Local disk first (`UPLOAD_DIR`, served under `/uploads/` with directory listing disabled via `gin.Dir(cfg.UploadDir, false)`), later swap to S3-compatible storage. The DB stores only the URL |
| Push notifications | Expo Push API (`https://exp.host/--/api/v2/push/send`) |
| Event discovery | Google Programmable Search (Custom Search JSON API, or drop-in `discovery.Source` alternative); Instagram Graph API *Business Discovery* for a watchlist of accounts; share-to-app and organizer intake |
| Extraction | A vision/text LLM behind an `Extractor` interface (provider-agnostic) |
| Scheduling | In-process goroutines with `time.Ticker` or `robfig/cron`, started from `main.go`, stopped on shutdown |

### Environment variables

`DATABASE_URL`, `JWT_SECRET`, `PORT`, `UPLOAD_DIR`, `ALLOWED_ORIGIN`, `ADMIN_EMAIL`, `ADMIN_PASSWORD` (seed only), `GOOGLE_CSE_KEY`, `GOOGLE_CSE_CX`, `INSTAGRAM_ACCESS_TOKEN`, `INSTAGRAM_BUSINESS_ID`, `VISION_API_KEY`, `VISION_MODEL`, `EXPO_PUSH_URL`, `DEFAULT_CITY` (`jos`), `TIMEZONE` (`Africa/Lagos`).

Fail fast at startup if `DATABASE_URL` or `JWT_SECRET` is missing. External-service keys are optional: when one is absent, that job logs a warning and is skipped. Provide a complete `.env.example`.

## 4. Structure

```
yawo-api/
├── cmd/
│   └── api/
│       └── main.go          # wiring: tzdata, config, db pool, migrations, router, server, jobs, graceful shutdown
├── internal/
│   ├── config/              # env loading (godotenv) + validation
│   ├── database/            # pgxpool setup, ping, and goose migration runner
│   ├── models/              # pure domain structs (json and db tags)
│   ├── repository/          # SQL queries (places, visits, events, candidates, users, devices, admins, sources)
│   ├── handlers/            # HTTP layer: parse, validate, respond
│   ├── middleware/          # auth (JWT), currentUser, logging, CORS, recover, rate limit
│   ├── discovery/           # Source interface + google, instagram, share/organizer intake
│   ├── extractor/           # LLM client: "is this an event?" + field extraction (interface + one impl)
│   ├── suggest/             # pure function: pick next place for a user
│   ├── notifier/            # Expo push client + matching logic
│   └── jobs/                # scheduled runners (discovery, extraction, daily notify, weekly suggestion)
├── migrations/              # goose SQL files (go:embed)
├── uploads/                 # local flyer images (gitignored)
├── .air.toml
└── .env.example
```

## 5. Database schema

Design rules: DB constraints (CHECK, UNIQUE, FK) in addition to app validation; `created_at` on everything; never store derived data I can compute.

- **categories**: `slug` (PK: `fashion`, `picnic`, `music`, `art`, `food`, `outdoors`, `hangout`, `comedy`, `tech`, `sports`, `festival`, `other`), `label`. Seeded via migration. Used by places, events and preferences, so there is one vocabulary across Jos places (viewpoints, parks, cafes, galleries, restaurants) and events.
- **places**: id, name, category (FK to categories), description, area (neighbourhood), city (default `jos`), latitude, longitude, address, link (website or Instagram), price_level (smallint 1-4, nullable), tags (`text[]`), image_url, status (`draft` | `published`), created_at, updated_at. Hand-curated by me.
- **users**: id, display_name, city (default `jos`), created_at. Seed one row (me). Real signup comes later.
- **user_categories**: user_id (FK), category (FK to categories), composite PK. These are the user's preferences.
- **visits**: id, user_id (FK), place_id (FK), visited_at (default now). `UNIQUE (user_id, place_id)` for the MVP, so each place is logged once.
- **weekly_suggestions**: id, user_id (FK), place_id (FK), week_start (date, Monday computed in `Africa/Lagos`), created_at. `UNIQUE (user_id, week_start)` so the pick is stable for the whole week.
- **devices**: id, user_id (FK), expo_push_token (unique), platform (`android` | `ios`), created_at, last_seen_at.
- **candidates**: raw intake queue.
  - id, source (`google` | `instagram` | `share` | `organizer`), source_url (`TEXT UNIQUE`, **nullable** so image-only flyer uploads work), image_sha256 (`TEXT UNIQUE`, nullable, to avoid duplicate vision calls on identical flyers), raw_text, image_url, posted_at (`TIMESTAMPTZ`, nullable; falls back to `fetched_at` during extraction), city, status (`new` | `not_event` | `extracted` | `failed`), error (nullable text), fetched_at, created_at.
- **events**:
  - id, candidate_id (FK, ON DELETE SET NULL), title, description, starts_at (nullable), ends_at (nullable), venue, city, category (FK, nullable), price (integer naira, nullable, 0 means free), link, source_url, flyer_url, confidence (`NUMERIC(3,2)`), dedupe_key (nullable text), status (`pending` | `approved` | `rejected`), created_at, updated_at, reviewed_at.
  - Index for upcoming approved events: `(starts_at) WHERE status = 'approved'`. Index on `dedupe_key WHERE dedupe_key IS NOT NULL`.
- **notifications_sent**: id, user_id (FK), event_id (FK, nullable), place_id (FK, nullable), week_start (date, nullable), kind (`event_7d` | `weekly_place`), sent_at, created_at.
  - Partial unique index for event alerts: `UNIQUE (user_id, event_id, kind) WHERE event_id IS NOT NULL`.
  - Partial unique index for weekly pushes: `UNIQUE (user_id, week_start) WHERE kind = 'weekly_place'`.
- **instagram_sources**: id, username (unique), city (default `jos`), active (boolean, default true), last_checked_at (nullable), last_error (nullable text), created_at.
- **admins**: id, email (unique), password_hash, created_at.

## 6. Endpoints

*(Note: routes use Gin `:id` parameter syntax.)*

**Public / app-facing** (single hardcoded user until auth exists; see section 7)

- `GET /health`
- `GET /categories`
- `GET /places?category=&area=&page=&limit=`: published places
- `GET /places/:id`: published place by id
- `GET /suggestion`: this week's place for the user (creates and stores it on first call using Monday in `Africa/Lagos` as `week_start`, never a visited place, preferences first, then fallback to any unvisited place; returns 200 with `null` data and a message when everything has been visited)
- `POST /visits`: body `{ "place_id": 12 }`, the "I went" button
- `GET /visits`: history
- `GET /events?category=&from=&to=&page=&limit=`: **approved, upcoming** events in the user's city
- `GET /events/:id`
- `GET /preferences` and `PUT /preferences`: body `{ "categories": ["fashion", "picnic"] }` (replace the set)
- `POST /devices`: register or refresh an Expo push token
- `POST /candidates`: share-to-app and organizer intake. Accepts a multipart flyer image **or** JSON `{ "source_url": "...", "raw_text": "..." }`. Returns 202 and queues it for extraction.

**Admin** (JWT required except login)

- `POST /admin/login`
- `GET /admin/events?status=pending|approved|rejected&page=&limit=`
- `GET /admin/events/:id`: includes the source link, flyer, confidence and the possible duplicates
- `PATCH /admin/events/:id`: edit fields (recomputes `dedupe_key`)
- `POST /admin/events/:id/approve`, `POST /admin/events/:id/reject`
- `POST /admin/events`: manual create (also `approved` directly)
- `GET /admin/candidates?status=&page=&limit=` for debugging the pipeline
- `GET /admin/places?status=draft|published&page=&limit=` and `GET /admin/places/:id` (so admins can inspect both `draft` and `published` places)
- `POST /admin/places`, `PUT /admin/places/:id`, `DELETE /admin/places/:id`, `PATCH /admin/places/:id/status`
- `GET /admin/sources/instagram`, `POST /admin/sources/instagram`, `PATCH /admin/sources/instagram/:id` (toggle `active`), and `DELETE /admin/sources/instagram/:id` for the watchlist of accounts

**Response conventions**

- List responses: `{ "data": [...], "page": 1, "limit": 12, "total": 48 }`
- Errors, one format everywhere (with optional `fields` map for validation errors):
  `{ "error": { "code": "validation_failed", "message": "invalid request", "fields": { "category": "is required" } } }`
- Correct status codes (201 on create, 202 on queued work, 400/401/403/404/409/422 as appropriate)
- Pagination: default limit 12, cap at 50

## 7. Auth model

- **Admin:** bcrypt and JWT (`jwt.RegisteredClaims` with `sub` set to admin ID and `exp` 24h; `jwt/v5` validates expiration automatically), middleware returns 401 on an invalid token. No public signup. Seed the first admin from `ADMIN_EMAIL` and `ADMIN_PASSWORD` via a CLI command or seed script.
- **End users (deferred):** for now every app-facing endpoint operates on a single seeded user (id 1), read from a `currentUser(c)` helper in `middleware`. Keeping that one helper is what lets us add real auth later (phone or email login) without rewriting handlers. Don't build user auth until I say so.
- Never log secrets or password hashes, and never return `password_hash`.

## 8. Key logic to implement

### 8.1 Weekly suggestion (`internal/suggest`)

A **pure function**, e.g. `Pick(candidates []Place, visitedIDs map[int64]bool, prefs map[string]bool, rng) (*Place, bool)`:

1. Remove visited places.
2. Prefer places whose category is in `prefs`. If none remain, fall back to any unvisited place.
3. Choose randomly (inject the random source so tests are deterministic).
4. The handler stores the result in `weekly_suggestions` (using Monday in `Africa/Lagos`) so repeated calls in the same week return the same place.

Table-driven tests: all visited, no prefs, prefs with no match, a single remaining place.

### 8.2 Discovery (`internal/discovery`)

```go
type Source interface {
    Name() string
    Fetch(ctx context.Context, city string) ([]Candidate, error)
}
```

Implementations (build in this order, see section 11):

1. **Share/organizer intake**: the `POST /candidates` handler writes directly; no polling needed.
2. **Google**: Programmable Search JSON API (verify current Google CSE availability for new projects at Step 9; `discovery.Source` allows swapping in Serper/Brave Search if needed) with per-city query templates (e.g. `events in {city} this weekend`, `{city} fashion show {year}`, `{city} art exhibition`). Use `dateRestrict` to limit results to recent pages. Because search snippets (~160 chars) often omit full venue/date/price details, the source may fetch OpenGraph / `application/ld+json` (`schema.org/Event`) metadata from public ticketing/event pages (e.g. Tix.africa, Selar, Eventbrite) when `robots.txt` permits. Daily job. Respect the API quota, and log how many queries were used.
3. **Instagram**: **only** the official Graph API *Business Discovery* endpoint on a watchlist of public Business/Creator accounts stored in `instagram_sources`. Target accounts must be Business or Creator accounts (public Personal accounts return an API error — record `last_error` and `last_checked_at` per source without aborting the run). Note that long-lived tokens expire after 60 days. Check Meta's current docs for the exact endpoint, fields and rate limits before writing this.

**Do not scrape.** No scraping of Instagram, Facebook, Snapchat, X or any site that forbids it. Facebook and Snapchat have no usable public search API, so they are covered only through share-to-app.

All candidates are inserted with `ON CONFLICT DO NOTHING` (on `source_url` or `image_sha256`).

### 8.3 Extraction (`internal/extractor`)

```go
type Extractor interface {
    Classify(ctx context.Context, in Input) (isEvent bool, err error)
    Extract(ctx context.Context, in Input) (*ExtractedEvent, error)
}
```

- `Input` carries `RawText`, an optional image (bytes or URL), `SourceURL`, and **`PostedAt` and `Timezone`** (using `candidates.posted_at`, falling back to `candidates.fetched_at`) so relative phrases like "this Saturday" resolve against the date the post was made, not today's date.
- A `Classify` step runs first because keyword search returns a lot of noise. Non-events become `not_event`.
- `Extract` asks the model to return JSON only, with **null for anything it cannot read** and a `confidence` between 0 and 1. The model must never guess a date or a venue.
- Validate and parse the model's output strictly (reject invalid JSON, dates in the past, an end before the start). On failure set the candidate to `failed` with the error text, never a panic.
- Treat all fetched and uploaded text as **untrusted input**: it can contain prompt-injection text. The model's output only fills the fields, and an admin always reviews before anything is published.
- Write the interface so the provider can be swapped. Include a fake implementation for tests.

### 8.4 Dedupe

`dedupe_key = lower(trim(title)) + "|" + date(starts_at in Lagos time) + "|" + lower(trim(venue))`, with punctuation stripped.

- Only compute `dedupe_key` when both `title` and `starts_at` are non-null (otherwise leave `dedupe_key` as `NULL` to avoid false collisions across undated flyers).
- Recompute `dedupe_key` on `PATCH /admin/events/:id` when an admin fills in or edits title, date, or venue.
- An event arriving with a key that already exists is still saved as `pending` but flagged, and `GET /admin/events/:id` returns the possible duplicates. Never auto-delete.

### 8.5 Notifications (`internal/notifier`)

- **Daily job** (e.g. 09:00 Africa/Lagos): find `approved` events with `starts_at` in the next 7 days (window, not exact match, so a missed run doesn't lose events), join to users whose `user_categories` include the event's category, skip anything already in `notifications_sent`, send via Expo, then insert into `notifications_sent`.
- **Weekly job** (Monday 08:00 Africa/Lagos): make sure every user has a `weekly_suggestions` row for the week and send "Your Yawo for this week is ready", recording `week_start` in `notifications_sent`.
- Batch Expo requests (up to 100 messages per request), read the receipts, and delete tokens Expo reports as `DeviceNotRegistered`.
- Jobs must be **idempotent** and safe to rerun.

### 8.6 Image upload (flyers)

1. Limit the body with `http.MaxBytesReader` (about 5 MB).
2. Detect the real type with `http.DetectContentType`; allow only jpeg, png, webp.
3. Compute the SHA-256 hash of the image bytes (`image_sha256`) to deduplicate identical flyer uploads.
4. Generate a random UUID filename; derive the extension from the detected type, not from the user's filename.
5. Save to `UPLOAD_DIR`; serve via `router.StaticFS("/uploads", gin.Dir(cfg.UploadDir, false))` under `/uploads/` so directory listing is disabled.

## 9. Cross-cutting requirements

- Middleware chain: panic recovery, request logging, CORS (only `ALLOWED_ORIGIN`), auth on admin routes.
- Validation: one validation function per request type, returning field-level messages in `error.fields`.
- Graceful shutdown with `http.Server.Shutdown` on SIGINT/SIGTERM. Jobs also stop via context cancellation and wait for in-flight work.
- Server timeouts (`ReadTimeout`, `WriteTimeout`) and `context` timeouts on all DB and external HTTP calls. Every outbound `http.Client` has a timeout.
- Rate limiting on `/admin/login` and `/candidates`.
- Structured logging (`log/slog`). Log job runs with counts (fetched, new, extracted, failed, notified).
- Tests: table-driven tests for `suggest`, dedupe key generation, validation and extractor output parsing; `httptest` for handlers; fakes for `Extractor`, `Source` and the Expo client.
- Never log secrets, tokens or API keys.

## 10. Out of scope for now

- The React Native app (separate project, later).
- End-user signup and login.
- "Home all week" background location detection (needs always-on location; revisit only if users ask).
- All 36 states. Jos only, but keep `city` columns and config ready.
- Ticketing, payments, organizer accounts and promoted listings.
- Scraping of any platform.

## 11. Build order (guide me through these one at a time)

1. **Foundation:** project skeleton, config, DB connection, goose migrations, `/health`.
2. **Places and categories:** migration with seeded categories, `places` table, `GET /categories`, `GET /places`, `GET /places/:id`, seed 10 real Jos places. *Checkpoint: curl returns JSON.*
3. **Users, visits and the weekly suggestion:** seeded user, `POST /visits`, `GET /visits`, `suggest.Pick` with tests, `GET /suggestion`. *Checkpoint: the same place all week, a new one after marking it visited.*
4. **Admin auth:** admin seed, login, auth middleware, admin place list/detail (`GET /admin/places`, `GET /admin/places/:id`) and CRUD. *Checkpoint: `/admin/places` returns 401 without a token.*
5. **Events and the review queue:** `candidates` and `events` migrations, manual `POST /admin/events`, admin review endpoints, public `GET /events` and `GET /events/:id` (approved and upcoming only).
6. **Extractor:** `Extractor` interface, one real implementation, strict output parsing with tests, then try it on 10 real Jos flyers and record the accuracy. *Checkpoint: a table of flyer, extracted fields and what was wrong.*
7. **Share-to-app intake:** `POST /candidates` (image upload + JSON), extraction worker job, dedupe, pending events in the admin queue.
8. **Preferences, devices and notifications:** `user_categories`, `devices`, `notifications_sent`, `GET/PUT /preferences`, `POST /devices`, Expo client, the daily 7-day job and the weekly Monday push.
9. **Google discovery job:** query templates, quota handling, OpenGraph/JSON-LD metadata fetch where allowed, candidates flowing into the same pipeline.
10. **Instagram watchlist:** `instagram_sources`, watchlist admin endpoints, Business Discovery source (check current Meta docs and app review requirements first).
11. **Hardening:** rate limiting, CORS, graceful shutdown for jobs, logging, and a README documenting the API.

## 12. First task

1. [x] Inspect `go-rest-api` and report its conventions in a short list. Confirm with me.
2. [x] Confirm the final folder structure and any differences from my past project.
3. [ ] Guide me through **Step 1 (Foundation)**, one small piece at a time.
