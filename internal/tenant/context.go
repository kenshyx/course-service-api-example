// Package tenant carries the current provider (tenant) identity through a
// request's context.Context. Keeping it in its own package lets both the
// transport layer (which extracts the provider from a header) and the store
// layer (which binds it to the database session) depend on it without creating
// an import cycle.
package tenant

import "context"

// ctxKey is an unexported type so no other package can collide with our context
// key — the standard idiom for context values.
type ctxKey struct{}

var providerKey ctxKey

// WithProviderID returns a copy of ctx that carries the given provider ID.
func WithProviderID(ctx context.Context, providerID string) context.Context {
	return context.WithValue(ctx, providerKey, providerID)
}

// ProviderID extracts the provider ID previously stored with WithProviderID.
// The boolean is false when no provider identity is present, which the store
// treats as an unauthenticated request and refuses to serve.
func ProviderID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(providerKey).(string)
	if !ok || id == "" {
		return "", false
	}
	return id, true
}
