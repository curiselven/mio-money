package mcp

type ExplainChangeInput struct {
	From              string `json:"from" jsonschema:"required start date, YYYY-MM-DD"`
	To                string `json:"to,omitempty" jsonschema:"end date, YYYY-MM-DD; defaults to today and must not be earlier than from"`
	ExcludeRealEstate bool   `json:"exclude_real_estate,omitempty" jsonschema:"omit flagged real estate and mortgages; default false"`
}
