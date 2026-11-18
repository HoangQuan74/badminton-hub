package constant

const (
	CommissionScopePlatform     = "PLATFORM"
	CommissionScopeOrganization = "ORGANIZATION"
	CommissionScopeVenue        = "VENUE"

	CommissionChangeUpsert = "UPSERT"
	CommissionChangeDelete = "DELETE"

	// 10000 basis points = 100%.
	CommissionRateMaxBPS = 10000
	// Upper bound for any flat amount on a rule, against typing mistakes.
	CommissionAmountMaxVND  = 100_000_000
	CommissionNoteMaxLength = 500
)
