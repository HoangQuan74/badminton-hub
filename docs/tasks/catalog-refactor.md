# Catalog structure and request authorization

## Accepted decisions

- Follow Identity's resource-prefixed files and separate domain services from
  persistence implementations. Transport has resource-owned folders.
- Identity continues to own tenants, venues, memberships and assignments.
- Identity issues authorization snapshots in signed access tokens; permission
  changes take effect on refresh or access-token expiry. This explicitly replaces
  the previous per-request Identity membership lookup for Catalog operations.
- Gateway verifies access tokens, calls the owning service for venue data and
  composes public responses. Catalog must not call Identity.
- Remove Catalog's Identity adapter after migrating its callers. Do not merely
  rename the client into another folder.
- Authenticate Gateway-to-Catalog request context; arbitrary caller-supplied
  actor, tenant, venue or permission headers must never grant access.

## Work

- [x] Split court/image business workflows from the broad ScopedRepository.
- [x] Separate PostgreSQL court/image repositories and S3 image storage.
- [x] Apply resource-prefixed file and constant naming; split SQL source by owner.
- [x] Separate court/image transport folders; keep response mapping resource-owned.
- [x] Add versioned authorization snapshot contracts and signed-token helpers.
- [x] Load Identity authorization snapshots at login and refresh.
- [x] Verify JWTs and forward authenticated request context at User Gateway.
- [x] Move venue data composition to Gateway; finish Catalog contract/caller cutover.
- [x] Replace Catalog's Identity lookups with local scope checks and remove adapter.
- [x] Update configuration examples and operational documentation.
- [x] Verify unit/race, repository, protocol and Gateway regression checks.
- [x] Review final dependency direction and record verification limits.

## Compatibility and verification

Keep public HTTP response shapes and error categories. Version internal contract
changes where required, update every repository consumer, and document any token
refresh/configuration or rollout prerequisites. Scope and permission claims must
be derived from Identity data rather than client-supplied IDs. Existing tokens
without authorization snapshots must fail closed on the new Catalog path.

Implementation and isolated verification are complete for this refactor.
No deployment or new commit has been performed.

## Delivered behavior

- Catalog has no Identity adapter, import, dial target, actor-ID request fields,
  or active v1 registration. Court/image services use separate v2 contracts.
- Domain services own court/image and snapshot decisions. Repositories implement
  typed domain ports and keep tenant predicates in writes.
- Identity portal admission is in Staff/Tenant services. Admin session rotation
  delegates to the shared Auth domain transaction flow. Refresh loads snapshot
  data through that same transaction, including with a one-connection pool.
- Gateway validates signature/issuer/audience/expiry/snapshot version and signs
  short-lived audience-bound Catalog context. Unsigned caller headers grant no
  access. Public images are fetched only after metadata and Identity visibility
  checks; dependency failures do not expose content.
- FE shares one refresh promise and refreshes grants after venue create/archive.
  Failed refresh has its own retry action without resubmitting the venue write.
- Remaining Staff assignment and Venue SQL policy extraction is tracked in
  `tenant-management.md`; it is not claimed complete here.

## Verification evidence (2026-11-15)

- `make -C be test` and `make -C be vet`: passed across modules with Go packages.
  Their loops now fail on errors and skip empty scaffolds.
- Identity/Catalog/User Gateway race tests with real disposable PostgreSQL and
  MinIO, plus HTTP snapshot/grant/revocation/public-image scenarios: passed via
  `bash be/tests/e2e/catalog/authorization.sh`.
  Final evidence: `/private/tmp/badminton-catalog-auth.BNL5UY/verification.log`.
  The harness removed its containers/network and stopped both service processes.
- Shared Platform and Socket race tests: passed. Builds of Platform, Identity,
  Catalog, Socket and User Gateway passed without writing repository binaries.
- FE lint, standalone typecheck and production build: passed. Browser acceptance
  of this snapshot change has not been rerun.
- Identity/Catalog SQLC v1.30.0 generation matches fresh output; SQLC vet passed.
  Catalog v2 Protobuf output matches the pinned generators.
- Local and application example Compose configurations parse successfully;
  `git diff --check` passed.
- Platform coverage gate remains failing at **75.2%**, against required 100%
  (72.2% before this work). New JWT/context helpers and changed Bearer parsing
  have 100% function coverage; the existing module-wide deficit remains.

## Release prerequisites and limits

Deploy the Identity snapshot issuer first, then switch Gateway/Catalog together
to v2. Refresh or log in existing access tokens. Configure distinct user-token
and Gateway-context keys, sharing each only with its intended participants.
Current HS256 credentials are implemented; asymmetric keys/JWKS, TLS/mTLS and
rotation remain planned in `service-communication.md`.

Applied migration history and the existing directory-transfer safety gate are
preserved. Production startup uses an existing S3 bucket; only disposable test
fixtures create their test bucket. Shared development databases were not changed.
Image upload crash/orphan reconciliation remains a separate operational task.
