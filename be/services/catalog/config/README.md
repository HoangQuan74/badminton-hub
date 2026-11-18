# Catalog configuration

`config.go` owns `CATALOG_DATABASE_URL`, `CATALOG_GRPC_ADDR`, shutdown/database
timeouts and `CATALOG_GATEWAY_CONTEXT_SECRET`. The context secret must be at least
32 characters, match User Gateway's Catalog context secret, and differ from the
Identity access-token key. Catalog has no Identity target or introspection client.

`CATALOG_S3_*` configures MinIO/S3. Provision the bucket and credentials separately;
Catalog uses an existing bucket and never creates it during startup.
