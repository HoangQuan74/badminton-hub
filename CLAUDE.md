# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

BadmintonHub is a multi-tenant badminton court marketplace: a B2B2C public booking site, an owner/staff portal, and a platform admin portal. `AGENTS.md` holds the short repository guidelines. `docs/ai-context/INDEX.md` lists the locked architecture decisions and AI working rules; read it before proposing architecture changes. `docs/09-project-conventions.md` is the authoritative engineering convention.

## Commands

Backend commands run from the repo root. `be/` itself is not a Go module; every service, gateway, `be/platform` and `contracts` is its own module, wired with `replace` directives.

```bash
make -C be test                # go test in every module (platform, services/*, gateways/*)
make -C be vet
make -C be build               # gateways + identity, catalog, booking, cron, payment (writes binaries into module dirs; gateway binaries are tracked — restore with git checkout)
make -C be coverage-platform   # be/platform must stay at 100% coverage
make -C be generate            # sqlc for identity, catalog, booking and payment; never hand-edit generated/sqlc
make -C be sqlc-check
make -C be migrate-create name=<name>   # Identity migrations; migrate-up/down need IDENTITY_DATABASE_URL

# Single module / single test: cd into the module first
cd be/services/catalog && go test ./test -run TestCreateCourt -race
```

Most tests live in each module's `test/` directory, not beside the source. Integration tests skip unless their env vars point to disposable, migrated infrastructure: `TEST_IDENTITY_DATABASE_URL`, `TEST_CATALOG_DATABASE_URL`, `TEST_CATALOG_S3_ENDPOINT`, `TEST_BOOKING_DATABASE_URL`, `TEST_PAYMENT_DATABASE_URL`. `be/tests/e2e/booking/court_blocks.sh`, `booking_flow.sh`, `manual_payment.sh` and `commission.sh` (need only `E2E_POSTGRES_URL`; shared setup in `lib.sh`) run Identity, Catalog, Booking, Payment, Cron and both Gateways as real processes. `be/tests/integration/<owner>/compose.yml` brings up that infrastructure. `be/tests/e2e/<journey>/*.sh` scripts spin up their own Compose project, then run the multi-service journeys.

Frontend (`fe/`): `npm ci`, `npm run dev:all` starts the user (5173), tenant (5174) and admin (5175) portals, each a Vite mode. Validate with `npm run lint`, `npm run typecheck` and `npm run build`; the frontend has no test runner.

For the local stack (Postgres, Redis, Mongo, Kafka, MinIO, migrations, seeds), use `devops/docker/compose.yml` as described in `devops/README.md`. Example: `docker compose --env-file .env -f docker/compose.yml up --build -d`, run from `devops/`.

## Architecture

Request paths:

```
FE --HTTPS/JSON--> User Gateway / Admin Gateway --gRPC--> service --> its own Postgres schema
FE --WSS--------> Socket Gateway --gRPC--> service (when required)
async cross-service work --> Kafka events (versioned, consumers idempotent)
```

- **Gateways** (`be/gateways/{user,admin,socket}`) are the only frontend entry points. They own the public HTTP contracts (`contracts/openapi`), JWT verification and response composition. User Gateway exposes the User and Tenant auth paths; Admin Gateway exposes the Admin auth paths. The frontend never calls a service directly. The remaining HTTP reverse proxy is for migration only and must not get new routes.
- **Services** (`be/services/*`) own business rules, schemas, migrations and authorization decisions. Identity, Catalog, Booking (blocks, holds, availability, commission rules), Payment (manual bank transfers reviewed by the venue) and Cron (hold expiry, payment-decision retries) are implemented. Consumer and notification are future or partial process boundaries. A service never imports another service's module and never queries another service's schema. Services communicate through versioned protos in `contracts/proto` (generated code in `contracts/gen`) or through Kafka.
- **`be/platform`** is infrastructure only: gRPC/HTTP server mechanics, `grpc/authcontext`, `security/token` and similar. It holds no domain rules.

### Authorization flow (Identity ↔ Gateway ↔ Catalog)

- Identity owns users, tenants, venues, tenant memberships and venue staff assignments. At login and refresh it issues access JWTs that carry an **authorization snapshot** (`contracts/auth/v1`).
- User Gateway verifies signature, issuer, audience, expiry and snapshot version. It then forwards a short-lived, audience-bound **signed request context** to Catalog. Unsigned actor or tenant headers must never grant access.
- Catalog owns courts and venue images. It enforces the snapshot locally and **has no Identity client**.
- Venue data is composed by the Gateway, which calls Identity and Catalog. Permission changes take effect only on token refresh or expiry.
- Catalog also owns opening hours and pricing (server-side `QuotePrice`); it learns venue timezone/status from `identity.venue.upserted.v1` (Identity outbox trigger → relay → Kafka → Catalog projection). Booking owns court blocks on one exclusion-constrained timeline and calls Catalog only with its own signed service context.
- Details: `docs/tasks/service-communication.md`, `docs/tasks/catalog-refactor.md`.

### Service internal layout (Identity is the reference)

Dependency chain: `cmd/<svc>` → `internal/app` → `transport/grpc/<module>` → `domain/<module>` → `repository/postgres/<module>` → sqlc `storage/postgres/generated`.

- `cmd` only loads config and runs the app. `internal/app` composes dependencies and owns DB lifecycle. Domain services own workflows and the repository interfaces; Postgres adapters implement those interfaces.
- Handwritten SQL lives in `storage/postgres/query/<module>.sql`. Migrations use golang-migrate up/down files under `storage/postgres/schema/migrations`. Migrations run as an explicit deploy step, never at startup, and must stay backward-compatible because rollback never migrates down.
- Errors and their gRPC/Postgres mappings live in `internal/exception`. Constants live in `internal/constant/<resource>_constant.go`. Files are resource-prefixed (`court_service.go`, `image_repository.go`).
- Gateway handlers use `HandleJSON[T]` or `Handle`; don't repeat binding or error switches. Errors are localized in English and Vietnamese via go-i18n (`?lang` overrides `Accept-Language`).
- Config is namespaced per owner (`IDENTITY_*`, `CATALOG_*`, `GATEWAY_*`, …). Services never share generic DB or Redis variables.

## Domain invariants to preserve

- Every owner/staff repository method filters by tenant. Tenant staff can reach all of their tenant's venues; venue staff only their assigned venues.
- PostgreSQL is the booking correctness boundary: overlap protection is in the DB. Redis is never the only lock.
- Online and walk-in bookings share one availability source. A booking and its outbox event commit atomically.
- Prices are computed and snapshotted server-side; never accept a price from the frontend.
- Timestamps are stored in UTC; each venue has an IANA timezone.
- Don't invent business rules outside the documents in `docs/`. When a contract or locked decision changes, update the relevant doc, ADR or service README in the same change.

## Conventions

- Go: gofmt, tabs. Use PascalCase or camelCase with initialisms preserved (`HTTPServer`, `userID`). Package names are lowercase and concatenated (`grpcclient`). Import aliases are camelCase (`identityGRPC`, `authPostgres`).
- TypeScript: two-space indent, PascalCase components, feature folders under `fe/src/features/<feature>` with files like `auth.api.ts`.
- Commit subjects use short prefixes: `feat:`, `fix:`, `ref:`, `docs:`.
