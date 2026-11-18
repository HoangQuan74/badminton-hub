# BadmintonHub DevOps

Local development uses the all-in-one Compose stack below. Dev and Production release instructions are in [RELEASE.md](RELEASE.md).

Run the complete local stack from this directory.

## Start

Run these commands from the `devops` directory. The local env file is ignored
by Git and can be created from the example:

```bash
cd devops
cp .env.example .env
```

### Dependencies

Start PostgreSQL, Redis, MongoDB, and Kafka:

```bash
docker compose --env-file .env -f docker/compose.yml up -d postgres redis mongodb kafka
```

Bootstrap the Kafka topics:

```bash
docker compose --env-file .env -f docker/compose.yml up -d kafka-init
```

The four topics are `booking.events`, `payment.events`,
`notification.commands`, and `payout.events`. `kafka-init` exits after the
topics exist; this is expected.

### Identity data

Apply Identity migrations and local development seed:

```bash
docker compose --env-file .env -f docker/compose.yml run --rm migrate
docker compose --env-file .env -f docker/compose.yml run --rm seed
```

Both commands are one-shot jobs and exit after success.

### Backend services

Start Identity:

```bash
docker compose --env-file .env -f docker/compose.yml up --build -d identity
```

Catalog starts automatically with the complete stack. Identity owns tenants,
venues and staff access; Catalog owns courts, venue images, opening hours and
pricing and listens on the internal gRPC address `catalog:9094`. Booking owns
court blocks (later holds and bookings) on `booking:9095`; `booking-migrate`
runs its migrations first.

Start Identity and the Socket service together:

```bash
docker compose --env-file .env -f docker/compose.yml --profile socket up --build -d identity socket
```

### Gateways

Start the User Gateway:

```bash
docker compose --env-file .env -f docker/compose.yml up --build -d user-gateway
```

Start the Admin Gateway:

```bash
docker compose --env-file .env -f docker/compose.yml --profile admin up --build -d admin-gateway
```

Start the Socket Gateway and its Socket service:

```bash
docker compose --env-file .env -f docker/compose.yml --profile socket up --build -d socket socket-gateway
```

### Web and complete stack

Start the web container after the User Gateway is healthy:

```bash
docker compose --env-file .env -f docker/compose.yml up --build -d web
```

Start every service, including Admin and Socket profiles, with one command:

```bash
docker compose --env-file .env -f docker/compose.yml --profile admin --profile socket up --build -d
```

Check all running and exited containers:

```bash
docker compose --env-file .env -f docker/compose.yml --profile admin --profile socket ps -a
```

Host processes connect through `localhost:19093`; Compose services use
`kafka:9092`. The four initial topics are `booking.events`, `payment.events`,
`notification.commands`, and `payout.events`.

The compose file has safe local defaults. Copy `.env.example` to `.env` only when you want to override ports or credentials.

Open `http://localhost:3000`.

Host ports use a project-specific range to avoid collisions with services already
running on your machine: User Gateway `18080`, Admin Gateway `18082`, Socket
Gateway `18083`, Identity PostgreSQL `15432`, Identity Redis `16379`, Gateway
Redis `16380`, and MongoDB `27018`.

The startup order is PostgreSQL, Redis, MongoDB, Kafka, Identity migrations,
Catalog migrations, development seeds, Identity, Catalog, User Gateway, Admin
Gateway, Socket service, Socket Gateway, and web. Nginx serves the React
application and proxies `/api`,
`/health`, and `/ready` to the User Gateway. The standalone Vite portals use
the configured local CORS allowlist.

Business calls target private gRPC service contracts. The current local HTTP
Identity listener is retained only for health checks and the migration bridge;
it is not a public service API.

## Demo account

```text
User portal
Email: user@badmintonhub.local
Password: Password@123

Tenant portal (owner)
Email: owner@badmintonhub.local
Password: Password@123

Tenant portal (tenant-wide staff)
Email: staff@badmintonhub.local
Password: Password@123

Tenant portal (venue staff; assigned to the first demo venue)
Email: venue-staff@badmintonhub.local
Password: Password@123

Admin portal
Email: admin@badmintonhub.local
Password: Password@123
```

The seed is idempotent and intended for local development only.

## Common commands

```bash
# Follow all application logs
docker compose --env-file .env -f docker/compose.yml --profile admin --profile socket logs -f

# Follow one service
docker compose --env-file .env -f docker/compose.yml logs -f identity

# Stop containers but keep data
docker compose --env-file .env -f docker/compose.yml --profile admin --profile socket down

# Reset all local data and start again
docker compose --env-file .env -f docker/compose.yml --profile admin --profile socket down -v
docker compose --env-file .env -f docker/compose.yml --profile admin --profile socket up --build -d

# Check API readiness through the web gateway
curl http://localhost:3000/ready
```

Do not reuse the local credentials or JWT secret in a deployed environment.

## Release assets

- `jenkins/Jenkinsfile`: validation, immutable image publishing, Dev deployment, and approved Production deployment.
- `environments/db`: DB VM services.
- `environments/app`: Web VM application services.
- `scripts/deploy.sh`: migration, deployment, and smoke-test orchestration.
- `scripts/rollback.sh`: application image rollback.
- `scripts/backup-db.sh`: PostgreSQL logical backup on the DB VM.
- `scripts/ensure-service-databases.sh`: idempotently prepare the PostgreSQL
  instance for service-owned schemas on an existing DB VM volume.

## Catalog sample data and images

### Gateway/Catalog authorization configuration

Identity emits authorization snapshots at login/refresh. User Gateway verifies
tokens with `USER_GATEWAY_JWT_SECRET` (matching `IDENTITY_JWT_SECRET`), then signs
Catalog request context with `USER_GATEWAY_CATALOG_CONTEXT_SECRET` (matching
`CATALOG_GATEWAY_CONTEXT_SECRET`). Use distinct keys of at least 32 characters.
Catalog no longer needs `CATALOG_IDENTITY_GRPC_TARGET`. Generic Identity aliases
such as `JWT_SECRET` and `DATABASE_URL` are not supported.

Deploy the Identity issuer before switching Gateway/Catalog together to Catalog
v2. Existing access tokens need refresh or login. Permission changes and new venue
grants take effect after refresh/expiry; FE refreshes after venue create/archive.
Public visibility is checked with Identity on each public request. The current
HS256 credential setup and future asymmetric/TLS rollout are described in
`docs/tasks/service-communication.md`. No production rollout is implied here.

### Schedule, pricing and court blocks

Design and decisions: `docs/tasks/venue-schedule-pricing.md`.

- **Venue events.** Identity writes `identity.venue.upserted.v1` to
  `identity.outbox_events` from a trigger on every venue write and relays it to
  the `identity.events` topic when `IDENTITY_KAFKA_BROKERS` is set. Catalog
  consumes it (`CATALOG_KAFKA_BROKERS`, group `CATALOG_KAFKA_GROUP_ID`) into
  `catalog.venue_schedules`. Without Kafka the events stay pending and
  schedule/pricing APIs answer `409 VENUE_NOT_SYNCED`. Identity migration
  `000006` enqueues one event per existing venue. Monitor the unpublished
  outbox count/age and the `catalog` consumer lag.
- **Trust keys** (distinct, at least 32 characters each):
  `USER_GATEWAY_BOOKING_CONTEXT_SECRET` = `BOOKING_GATEWAY_CONTEXT_SECRET`
  (Gateway to Booking) and `BOOKING_CATALOG_CONTEXT_SECRET` =
  `CATALOG_BOOKING_CONTEXT_SECRET` (Booking to Catalog). Catalog accepts the
  Booking context only for service RPCs, never as a tenant user. Without the
  Gateway key, court-block routes answer `503 DEPENDENCY_UNAVAILABLE`.
- **Database.** Booking migration `000001` runs `CREATE EXTENSION btree_gist`.
  Where the migration role cannot create extensions, create it once with a
  privileged role before deploying. The `x-migrations-table` suffix keeps each
  service's migration history separate in a co-located database.
- **Holds, Cron and Payment.** Booking holds courts for `BOOKING_HOLD_TTL`
  (default 15m). Cron (`cron` service) calls `Booking.ExpireHolds` with
  `CRON_BOOKING_CONTEXT_SECRET` = `BOOKING_CRON_CONTEXT_SECRET`, and
  `Payment.SyncBookingDecisions` with `CRON_PAYMENT_CONTEXT_SECRET` =
  `PAYMENT_CRON_CONTEXT_SECRET`. Payment (`payment`, `payment-migrate`) runs
  manual bank transfers (`docs/tasks/manual-payment.md`): it calls Booking with
  `PAYMENT_BOOKING_CONTEXT_SECRET` = `BOOKING_PAYMENT_CONTEXT_SECRET` and is
  reached by the Gateway with `USER_GATEWAY_PAYMENT_CONTEXT_SECRET` =
  `PAYMENT_GATEWAY_CONTEXT_SECRET`. Transfer evidence and QR images (up to
  5 MiB) are stored in the `payment` schema; include it in backups. Booking
  publishes `booking.confirmed.v1` from its outbox when `BOOKING_KAFKA_BROKERS`
  is set. Monitor payments with `booking_sync = 'PENDING'`.
- **Commission rules.** Booking owns them (`docs/tasks/commission.md`). The
  Admin Gateway serves `/api/v1/admin/commission-rules` only when
  `ADMIN_GATEWAY_BOOKING_CONTEXT_SECRET` (= `BOOKING_ADMIN_CONTEXT_SECRET`) is
  set; it then needs `ADMIN_GATEWAY_JWT_SECRET` (= `IDENTITY_JWT_SECRET`) and
  `ADMIN_GATEWAY_BOOKING_GRPC_TARGET`. Migration `000004` seeds a 5% PLATFORM
  rule; change it from the admin portal.
- **Venue publication.** Owners submit DRAFT venues; platform admins publish
  or return them in the admin portal (`/api/v1/admin/venues`).
- **End-to-end check** without Docker, against any disposable PostgreSQL 17:

  ```bash
  E2E_POSTGRES_URL='postgres://postgres@127.0.0.1:5432/postgres?sslmode=disable' \
    be/tests/e2e/booking/court_blocks.sh   # also: booking_flow.sh, manual_payment.sh, commission.sh
  ```

### Local fixtures and storage

The Identity tenant seed creates an active demo organization, tenant and venue
staff assignments, two published venues and one draft venue. The Catalog seed
creates six courts. Rerun the local seeds without resetting existing rows:

```bash
docker compose --env-file .env -f docker/compose.yml run --rm identity-tenant-seed
docker compose --env-file .env -f docker/compose.yml run --rm catalog-seed
```

Catalog image storage uses a private S3-compatible bucket. Local Compose builds
MinIO from pinned upstream source. Create the bucket named by `CATALOG_S3_BUCKET`
in the MinIO console before uploading images; Catalog uses an existing bucket.
The local console is `http://localhost:19001`; credentials in `.env.example` are
for local development only. The first build needs network access to GitHub and
Go modules. The MinIO source repository is archived, so use a maintained S3
service and separately provisioned credentials for deployed environments.
See `be/services/catalog/README.md` for image endpoints and limits.

## Existing Catalog tenant cutover

Plan a maintenance window and back up both databases. Stop **all** tenant,
venue and staff writers in both the old and new services until the transfer and
verification finish. Apply Identity migration `000003` and Catalog migration
`000005`. The latter freezes legacy directory tables and blocks Catalog startup
when they contain data. Do not run the development tenant seed against existing
data. Install `psql` on the operator host and set the two connection URLs in
the environment without printing credentials:

```bash
export SOURCE_CATALOG_DATABASE_URL='<catalog-postgres-url>'
export TARGET_IDENTITY_DATABASE_URL='<identity-postgres-url>'
python3 devops/scripts/backfill-identity-tenants.py \
  --apply --confirm-all-tenant-writes-stopped
```

Run the command from the repository root. It copies organizations, memberships
and venues without overwriting Identity data, checks every copied field and
rechecks the frozen source before opening the Catalog startup gate. Existing
user IDs must already exist in Identity. Conflicts or missing users abort the
Identity transaction and leave Catalog blocked. If the source changes after
the Identity transaction commits, reconcile explicitly before retrying. The
tool captures each export in memory and rejects tables over 100,000 rows or
50 MiB after capture; plan a separate migration for larger datasets.

Verify counts and sampled records, then start Identity, Catalog and Gateway in
that order and verify tenant and venue access before reopening writes. Legacy
tables are retained for recovery. Do not roll back application traffic after
new Identity writes until a reverse synchronization and full parity check are
complete; Catalog's down migration only checks its own foreign-key references.
No dual-write or automatic reverse synchronization is provided.
