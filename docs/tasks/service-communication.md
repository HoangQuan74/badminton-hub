# Service communication plan

## Outcome and accepted decisions

Keep services independently responsible for their data and business rules.
Authenticate requests without synchronous Identity introspection on every
Catalog operation. Preserve public HTTP behavior while removing Catalog's
Identity dependency.

The user accepted these decisions:

- Identity remains the owner of tenants, venues and staff assignments.
- Access tokens contain authorization snapshots. Revocation, role changes and
  newly granted venue access reach Catalog at token refresh/expiry.
- Gateway calls the owning service for venue data and composes responses.
- Catalog's Identity adapter is removed after the caller cutover.
- Resource modules, services, repository implementations and transports have
  separate ownership and predictable filenames.

## Current evidence

- Identity previously issued access JWTs with only subject and timestamps.
  Gateway and Catalog both called Identity for current-user lookup, and Catalog
  called Identity again for venue membership decisions.
- Catalog's ScopedRepository mixed storage, remote authorization and response
  composition. The current refactor separates those responsibilities.
- Identity already owns venue lifecycle and assignment data. Catalog owns court
  and image persistence. Neither service may read the other's schema.
- Phase 1 source changes and isolated verification are complete. No deployment
  or production verification is implied; evidence lives in `catalog-refactor.md`.

## Request and trust boundaries

```mermaid
sequenceDiagram
    participant U as Client
    participant I as Identity
    participant G as Gateway
    participant C as Catalog
    U->>G: Login or refresh
    G->>I: Owning auth RPC
    I->>I: Read current account, memberships and permissions
    I-->>G: Signed access token with authorization snapshot
    G-->>U: Token pair
    U->>G: Court/image request + access token
    G->>G: Verify signature, issuer, audience, expiry and snapshot version
    G->>C: RPC + short-lived authenticated request context
    C->>C: Verify caller context; enforce resource and tenant policy
    C-->>G: Court/image result
    G-->>U: Existing HTTP response
```

For venue data, Gateway calls Identity directly. When a response includes courts,
Gateway also calls Catalog and composes the result. Current venue lists use
serial court lookups within one overall deadline; add an owner-defined batch
read when measured list cardinality/latency justifies it. A standalone court write
must not depend on an Identity round trip while its access snapshot is valid.

An access token authenticates the user. A separate, audience-bound service
credential authenticates the caller service. Do not accept unsigned actor/role
headers. Caller identity comes only from the signed `x-auth-context`; the
unsigned `x-service-identity` header is no longer sent or read. A request
context must never extend the originating user's expiry or gain extra scopes.
Use separate issuers/audiences and keys for access tokens and internal context.
These boundaries follow [RFC 8725](https://www.rfc-editor.org/rfc/rfc8725.html).

## Ownership and folder conventions

| Responsibility | Owner/location |
| --- | --- |
| Login, refresh and current authorization snapshot | Identity domain services |
| Tenant/venue/membership authority | Identity |
| JWT verification, HTTP binding and response composition | Gateway |
| Court/image decisions and tenant scope checks | Catalog domain services |
| PostgreSQL/S3 operations | Owning service repository implementations |
| gRPC/JWT/context mechanics without business policy | `be/platform` |
| Versioned wire and claim contracts | `contracts` |

Each resource uses `domain/<resource>/<resource>_service.go`,
`<resource>_input.go` and `<resource>_repository.go`. Implementations live under
`repository/<technology>/<resource>`. Transport uses
`transport/grpc/<resource>/<resource>_server.go`, `<resource>_handler.go` and
`<resource>_response.go`. Shared conversion belongs in the corresponding layer's
`helper` folder. Statuses and limits live under `internal/constant`.

## When a service should call another service

Allow a synchronous call when a business operation needs data or a decision
owned by another service and a local snapshot would be incorrect. Define a
narrow outbound port in the consuming domain and implement the gRPC client
outside the domain. A future data client belongs under `internal/client/<owner>`;
do not recreate the removed per-request Identity auth client under a new name.

Examples include Booking requesting current court configuration, or Payment
requesting the authoritative booking amount. Carry authenticated service identity
and, when acting for a user, a bounded delegated user/tenant context. Background
jobs use explicit service permissions instead of fabricated user identities.

Use events when a consumer may tolerate delayed state or needs durable fan-out.
Use an outbox/inbox only when that workflow actually needs reliable delivery.
Do not add Kafka, Redis permission caches or a service mesh merely to avoid a
small, justified business RPC. Do not make authorization depend on a chain of
current-user lookups.

## Phased delivery

| Phase | Status | Work | Acceptance |
| --- | --- | --- | --- |
| 1 — current change | Complete locally | Version claim snapshot; issue it at login/refresh; refactor Catalog modules; authenticate Gateway context; move venue composition; remove Identity adapter and obsolete registrations | Unit/protocol/Gateway/DB checks; no Catalog Identity imports or dial target; forged context rejected; public responses remain compatible |
| 2 — internal credentials | Planned | Provision asymmetric service signing keys or workload identity; configure TLS/mTLS, trusted issuers, audience allowlists, `kid`, JWKS caching and rotation | Unknown caller/key/audience denied; rotation tested; private key never distributed to verifiers |
| 3 — business RPC clients | Planned | Add concrete clients only for an implemented Booking/Payment workflow; caller-owned timeout budget, trace propagation, explicit status mapping and narrow ports | Dependency outage/timeout tests; no cross-schema reads; authorization and tenant checks at owner |
| 4 — asynchronous workflows | Planned | Implement agreed events, outbox/inbox and reconciliation for a real multi-owner state change | Duplicate/out-of-order/crash recovery and persisted business invariants verified |
| 5 — release gate | Planned | Deploy credentials/owners before callers; refresh access tokens; observe errors/latency; remove retired runtime paths | Verified end-to-end UI/API outcomes and rollback procedure; no active compatibility fallback |

Phase 1 uses explicitly configured signing secrets with the existing HS256
deployment. This is not the target production key-distribution model. Phase 2
must complete before claiming asymmetric workload authentication or production
key rotation. No automatic transition to weaker or unverified credentials is
allowed if configuration is missing.

## Contract and rollout prerequisites

Catalog now registers separate v2 Court/Image services. v1 source/generated files
remain wire history, with no active registration or compatibility fallback.
Gateway and Catalog require a coordinated v2 cutover; deploy Identity's snapshot
issuer first. Refresh or re-login existing subject-only access tokens. Roll back
compatible images/configuration together, without automatic migration-down.

Configure separate access-token and Gateway-context keys. Gateway must share the
former with Identity and the latter with Catalog. Context expiry is capped at
one minute and never exceeds the user token expiry. Keep gRPC private. The
current HS256 key holders are trusted issuers; asymmetric verification and
transport authentication remain Phase 2 work.

Snapshots include authorized venue IDs and permissions, so token size grows with
access scope. Before onboarding high-cardinality tenants, define and test an
explicit maximum token/header size and scope budget across ingress and gRPC.
Do not silently truncate grants or fall back to per-request introspection.

## Deadlines, errors and retries

Propagate caller cancellation. Each outbound call has a bounded budget no longer
than the remaining parent deadline. Set budgets from the user-visible operation;
do not restart a fresh timeout at every hop. See the official
[gRPC deadline guide](https://grpc.io/docs/guides/deadlines/).

Distinguish unauthenticated, forbidden, not found, dependency unavailable,
deadline exceeded and internal failures. A failed dependency lookup must not
become a successful empty result or a not-found fallback.

Retry safe reads only within an explicit retry budget. Retry commands only when
the owner provides idempotency and a stable result for duplicate requests. A
timeout after a write is an unknown outcome; reconcile with the owner before
repeating an unsafe command. Configure one retry owner and avoid retry chains.
See [gRPC retry behavior](https://grpc.io/docs/guides/retry/).

## Public reads and data ownership

Gateway must ask Identity for current public visibility before exposing venue
data or image content. JWT snapshots do not authorize publishing draft venues.
Gateway resolves the image metadata first, verifies venue visibility with
Identity, and only then requests image content from Catalog. Failure remains
closed and responses remain `no-store`.

Keep organization and venue predicates in Catalog writes even after verifying
claims. A valid user in tenant A must never update a court in tenant B. New
venues/assignments require a refreshed snapshot before granting court/image
access; callers must handle that explicitly.

## Verification and cleanup gates

- Token tampering, wrong algorithm/issuer/audience, expiry, missing snapshot and
  unknown snapshot version fail closed.
- Raw incoming actor/role/context headers cannot bypass Gateway authentication.
- Gateway context expires no later than the user token and cannot be replayed
  at another audience.
- Court/image operations use the snapshot without Identity calls; removing a
  membership affects a newly refreshed token and does not silently reinterpret
  the accepted lifetime of an existing token.
- Draft/archived venue public data stays hidden; Identity failure returns a
  dependency error without leaking images.
- Repository SQL retains tenant predicates and image failure cleanup remains
  bounded and testable.
- Run relevant Go tests/race/vet/build, contract generation checks and isolated
  PostgreSQL/Gateway verification. Report skipped infrastructure tests explicitly.
- Record config changes, token refresh requirements and internal API version
  cutover. Roll back application images/configuration together; do not run
  destructive migration-down as an application rollback.

## Identity cleanup

The scan currently finds no active Identity compatibility adapter or aggregate
admin registration. Remaining historical wording in migration comments and task
notes does not establish a runtime path. Remove inaccurate current guidance,
obsolete code and caller fallbacks, while preserving applied migration behavior
and versioned wire history needed for compatibility analysis.

Two audited gaps are now resolved: portal admission belongs to Staff/Tenant
services, and Staff session rotation delegates to the shared Auth domain
transaction flow. Staff assignment eligibility and Venue access policy still
have SQL-owned decisions and remain tracked in `tenant-management.md`; this
change does not claim the entire Identity domain migration is complete.
