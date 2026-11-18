# Catalog service

Identity owns organizations, venues, staff memberships and venue assignments.
Catalog owns courts, image metadata and private object storage. It exposes
`catalog.v2.CatalogCourtService` and `catalog.v2.CatalogImageService`; it has no
Identity client, adapter or database access.

Identity issues versioned authorization snapshots at login and refresh. User
Gateway verifies access JWTs locally and sends a signed, short-lived request
context to Catalog. Catalog verifies that context and applies court/image policy
in domain services, retaining tenant predicates in repository writes. Permission
changes and new venue grants take effect after refresh or access-token expiry.
Public venue visibility is still checked live with Identity by Gateway.

## Module organization

- `internal/domain/court`, `image`, `access`: business decisions and repository ports.
- `internal/repository/postgres/court`, `image`: SQLC persistence implementations.
- `internal/repository/objectstore/s3`: image storage implementation.
- `internal/transport/grpc/court`, `image`: resource-prefixed server, handler and response files.
- `internal/transport/grpc/helper`: shared authenticated-context binding.
- `internal/app`: configuration-driven composition and resource lifecycle.
- `internal/constant` and `internal/exception`: shared limits, states and error mappings.

Handlers bind input, call the domain service and map responses/errors. They do not
coordinate storage or perform remote permission lookups. Venue CRUD remains in
Identity; Gateway composes venue data with Catalog court data.

## Configuration and cutover

Set `CATALOG_DATABASE_URL` and `CATALOG_GATEWAY_CONTEXT_SECRET` (at least 32
characters, distinct from the access-token key). User Gateway must use the same
context key via `USER_GATEWAY_CATALOG_CONTEXT_SECRET` and Identity's access-token
key via `USER_GATEWAY_JWT_SECRET`. `CATALOG_IDENTITY_GRPC_TARGET` is removed.
Missing keys fail startup. Current signing uses explicitly configured HS256
secrets; asymmetric credentials/TLS/key rotation are a separate planned phase.

Deploy Identity's claim issuer first, then cut Gateway and Catalog over together
to v2. Subject-only tokens require refresh or login. The v1 files remain contract
history; Catalog no longer registers v1 RPCs and has no runtime fallback. Rollback
must restore compatible application images and configuration together.

`internal/repository/postgres/readiness` retains the existing data-transfer gate
for databases that still contain Catalog-owned directory data. Its cutover safety
check does not call Identity. Do not bypass it or rewrite applied migrations.
See [service communication plan](../../../docs/tasks/service-communication.md).

## Errors

`internal/exception` owns domain/configuration/storage errors, gRPC status mapping
and PostgreSQL conflict classification. Domain services return errors; transport
maps them. Gateway maps dependency failures separately from empty/not-found data.

## Database queries and checks

Edit SQL in `internal/storage/postgres/query/` and regenerate the sqlc output
with `make -C be generate` from the repository root. Run `make -C be sqlc-check`
and `cd be/services/catalog && go test ./...` before delivery. Integration tests
require a dedicated disposable PostgreSQL database via `TEST_CATALOG_DATABASE_URL`.

## Catalog endpoints

The User Gateway exposes tenant-scoped organization/venue CRUD through Identity,
court/image operations through Catalog, and composed public venue list/detail. A verified `tenant_owner` can create an
organization; Identity creates its owner membership atomically and sets the
organization to `PENDING_VERIFICATION`. Only pending organizations can be
archived; active organizations require the separate administrative lifecycle.
Organization approval and customer-to-owner onboarding are not implemented by
these endpoints. Tenant owners can create a `DRAFT` venue in an active
organization, edit its fields, and archive it. Tenant staff can read all venues
in their tenant; venue staff can read only assigned venues. Archive
preserves its courts and images and removes the venue from public reads. Approval
and publication are separate workflows; these endpoints do not publish venues.
The complete HTTP contract is `contracts/openapi/user-gateway.yaml`.

Migrations `000002` and `000004` add `ARCHIVED` states. Their down migrations
refuse to run until archived records are explicitly restored to a supported
state. They do not silently rewrite existing data.

## Local seed

Identity `dev.sql` seeds accounts; `tenant-dev.sql` seeds one active organization,
owner/staff memberships and three venues; the Catalog seed creates six courts. They are for local use and
use `ON CONFLICT DO NOTHING`, so rerunning does not reset edits. See
`devops/README.md` for seed commands and the existing-data cutover procedure.
The owner and staff credentials are documented in `devops/README.md`.

## Venue images

Images use an S3-compatible private bucket. Set `CATALOG_S3_ENABLED=true`,
`CATALOG_S3_BUCKET`, and `CATALOG_S3_REGION`; set `CATALOG_S3_ENDPOINT` for
MinIO or another compatible endpoint. If `CATALOG_S3_ACCESS_KEY` and
`CATALOG_S3_SECRET_KEY` are unset, the AWS SDK default credential chain is used.
Provision the bucket and credentials separately. Local Compose builds MinIO
from a pinned upstream source revision; create the configured bucket through
the MinIO console before uploading images. Catalog only reads connection
settings and uses the existing bucket. Image storage is disabled by default for a host
process; when disabled, image endpoints return a dependency error.

- `POST /api/v1/tenant/venues/{venue_id}/images`: owner bearer token and
  `multipart/form-data` field `file`. Accepts JPEG/PNG up to 2 MiB and 16
  million pixels. Uploads are not idempotent; retrying can create another image.
- `GET /api/v1/tenant/venues/{venue_id}/images` lists images for active members;
  returned tenant URLs require a bearer token, including for draft previews.
  Access follows the token snapshot until refresh/expiry.
- `GET /api/v1/venues/{venue_id}/images` and
  `GET /api/v1/venue-images/{image_id}` expose images only while the venue is
  published. Responses are not cached, so later archive is respected.

Example, with a local tenant token and seed venue:

```bash
curl -X POST "$BASE_URL/api/v1/tenant/venues/20000000-0000-4000-8000-000000000001/images" \
  -H "Authorization: Bearer $TENANT_TOKEN" \
  -F 'file=@/path/to/venue.jpg'
```

Catalog uploads the object before inserting metadata and attempts to delete the
object if the write fails. A process crash or failed cleanup can leave an orphan;
a reconciliation job is still needed before claiming production-ready recovery.
Archive does not delete images. The `000003` down migration drops image metadata
and does not delete bucket objects; backups and explicit cleanup are required.

## Disposable HTTP E2E

Run from the repository root with Docker and Go available:

```bash
bash be/tests/e2e/catalog/authorization.sh
```

The harness creates its own PostgreSQL/MinIO project, applies migrations and both
Identity seed files, runs Identity/Catalog/Gateway tests with race detection, and
checks real HTTP court/image operations, tenant isolation, refreshed claims,
revocation snapshot behavior and public image visibility. Only this disposable
fixture provisions a test bucket; production startup never creates buckets.
The harness stops its processes and Compose project on exit and retains logs in
the printed temporary evidence directory. It does not touch the shared stack.
