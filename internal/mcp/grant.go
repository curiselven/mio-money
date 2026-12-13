package mcp

import "context"

type grantIDKey struct{}

// WithGrantID attaches the authenticated grant to an HTTP request context so
// the initialize notification can record its clientInfo.
func WithGrantID(ctx context.Context, grantID string) context.Context {
	return context.WithValue(ctx, grantIDKey{}, grantID)
}

// GrantID returns the grant attached by the HTTP authentication layer, or an
// empty string for stdio and legacy read-only connections.
func GrantID(ctx context.Context) string {
	grantID, _ := ctx.Value(grantIDKey{}).(string)
	return grantID
}
