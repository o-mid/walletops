# WalletOps Companion

Ops console for **simulated** wallet events. A partner posts an HMAC-signed webhook. The Go API stores the event once per idempotency key. An in-process worker claims the row, retries failures, and matches alert rules. The Flutter client lists events, shows queue health, and can request a schema-checked summary.

No real custody, keys, or on-chain sends.

## Quickstart

These commands were run against this tree with Docker Compose, Go 1.22, and Flutter 3.38.6 on Linux. The Flutter app itself was **not** launched on a device, emulator, or simulator.

```bash
# API + Postgres
docker compose up --build -d
curl -sS http://127.0.0.1:8080/v1/health
# status=ok, plus worker and queue.by_status

# Demo user, user_ref mapping, two signed webhooks
./scripts/seed_webhooks.sh
```

Health returned `status=ok`. The seed script registered `demo-user-1@walletops.local`, mapped `user_ref=demo-user-1`, and posted two signed events. A second seed run returned HTTP 200 for those same idempotency keys.

Sign in on the API with the same demo account:

```bash
curl -sS -X POST http://127.0.0.1:8080/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"demo-user-1@walletops.local","password":"ops-secret-1"}'
```

Mobile (needs a Flutter SDK; not run on a device here):

```bash
cd mobile
flutter pub get
flutter run --dart-define=API_BASE=http://127.0.0.1:8080
# Android emulator: API_BASE=http://10.0.2.2:8080
# Physical device on the same LAN: use the host machine's LAN IP, not 127.0.0.1
```

In the app: sign in as `demo-user-1@walletops.local` / `ops-secret-1`, then **Events → Run live demo**. That path calls `POST /v1/demo/simulate` and creates the **Demo balance watch** rule (`balance_drop`, amount ≤ 100). Partner HMAC ingest stays on `POST /v1/webhooks/events`.

Compose sets `DEMO_PROCESS_DELAY_MS=2500` so a claimed event stays `processing` long enough to see in the UI.

## Architecture

```
Partner / seed script
        |  POST /v1/webhooks/events
        |  X-Signature: sha256=<hmac of raw body>
        v
   Go API  ---- JWT ----  Flutter client
        |  auth, events, alert rules, demo inject, summarize
        v
    Postgres
        ^
        |  claim / retry / match
   in-process worker
```

Ingest path:

1. Reject a missing or invalid HMAC with 401.
2. Require `idempotency_key`, `type`, `user_ref`, and a JSON object payload.
3. Map `user_ref` to a user. Unknown refs return 404.
4. Insert `pending`. A replay of the same key and body returns the original event with 200. The same key with a different type or payload returns 409.

Worker path:

1. Claim one eligible row with `FOR UPDATE SKIP LOCKED`.
2. Eligible means `pending`, retriable `failed` after backoff, or `processing` whose `claimed_at` lease expired (45s).
3. Match enabled rules for that user and event type. A rule matches when `threshold` is null, or when payload `amount` is present and `amount <= threshold`.
4. Mark `processed`, or `failed` and retry up to 5 attempts with backoff capped at 60s.

More detail: [`docs/architecture.md`](docs/architecture.md). Threat notes: [`docs/threat-model.md`](docs/threat-model.md).

## Reliability checks

| Concern | Behavior |
|---------|----------|
| Forged webhook | HMAC-SHA256 over the raw body |
| Duplicate delivery | Unique `(user_id, idempotency_key)`; same body returns the same event |
| Conflicting replay | Same key, different body → 409 |
| Concurrent workers | `FOR UPDATE SKIP LOCKED` |
| Crash mid-process | `claimed_at` lease; stale `processing` rows become claimable |
| Retry | Failed attempts back off up to 5 tries |

Open `api/internal/webhook/handler_test.go` and `api/internal/worker/worker_test.go`.

## Env

Copy `.env.example` to `.env` if you run the API outside Compose. Compose already injects local defaults.

| Var | Purpose |
|-----|---------|
| `DATABASE_URL` | Postgres DSN |
| `JWT_SECRET` | Access token signing |
| `WEBHOOK_SECRET` | HMAC for `/v1/webhooks/events` |
| `AI_PROVIDER` | `mock` (default) or `openai` |
| `AI_API_KEY` | Required if `openai` |
| `HTTP_ADDR` | API bind (`:8080`) |
| `DEMO_PROCESS_DELAY_MS` | Hold claimed events in `processing` (Compose uses 2500) |

## Tests

CI runs Go format, vet, and tests against Postgres, then Flutter analyze and test against a Compose API. See [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

```bash
# API tests. Stop the api container first so its worker does not claim test rows.
docker compose stop api
cd api && DATABASE_URL='postgres://walletops:walletops@localhost:5432/walletops?sslmode=disable' go test ./...
gofmt -l .
go vet ./...

# Mobile. API must be up on :8080 for the integration tests in mobile/test.
docker compose start api
cd mobile && flutter pub get && flutter analyze && flutter test --dart-define=API_BASE=http://127.0.0.1:8080
```

Module path: `github.com/omid/walletops/api`.

## Known limits

- HMAC covers the raw body only. There is no timestamp or nonce, so a captured signed request can be replayed. Idempotency stops a second row; it does not expire the signature.
- `GET /v1/health` is unauthenticated and reports queue counts for the whole database.
- Demo passwords and webhook secrets in Compose and `.env.example` are local defaults.
- `scripts/seed_webhooks.sh` maps `user_ref` with `docker compose exec` into Postgres. There is no public API for that mapping.
- The worker runs inside the API process. Stopping the API stops claiming.
- Summaries use the mock provider unless `AI_PROVIDER=openai`. The OpenAI path was not exercised in this pass.
- The Flutter client was analyzed and tested on Linux. It was not run on iOS, Android, or a physical device here.
- List endpoints return at most 100 events.
