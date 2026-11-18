-- name: IdentityCutoverReady :one
SELECT ready FROM catalog.identity_cutover_state WHERE singleton = TRUE;
