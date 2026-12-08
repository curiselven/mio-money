package mcp

type DataHealthInput struct {
	StaleAfterDays int `json:"stale_after_days,omitempty" jsonschema:"age in days after which a snapshot counts as stale; defaults to 30"`
}
