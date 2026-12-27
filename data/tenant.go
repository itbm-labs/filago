package data

import (
	"context"
	"errors"
	"fmt"
)

const defaultTenantColumn = "tenant_id"

type tenantContextKey struct{}

// ContextWithTenant returns a context that carries the active tenant ID. The panel sets it
// for each request, so that repositories can scope operations that have no tenant argument,
// such as Attach and Associate.
func ContextWithTenant(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, tenantContextKey{}, tenantID)
}

// TenantFromContext returns the active tenant ID, or an empty string.
func TenantFromContext(ctx context.Context) string {
	tenantID, _ := ctx.Value(tenantContextKey{}).(string)
	return tenantID
}

// TenantColumnProvider is optionally implemented by Repository[T] backends to name the
// column that holds the tenant of a record. An empty name means that the records do not
// belong to a tenant. Without this interface, the column is "tenant_id".
type TenantColumnProvider interface {
	TenantColumn() string
}

// AssignTenant writes tenantID to the tenant column of record. It returns an error when the
// repository names a tenant column that it cannot write, because the record would then be
// saved outside the tenant. A model without the default "tenant_id" column is not changed.
func AssignTenant[T any](repo Repository[T], record *T, tenantID string) error {
	if tenantID == "" {
		return nil
	}
	column := defaultTenantColumn
	provider, named := baseRepository(repo).(TenantColumnProvider)
	if named {
		column = provider.TenantColumn()
	}
	if column == "" {
		return nil
	}
	err := WritePath(record, column, tenantID)
	if err != nil && (named || !errors.Is(err, ErrInvalidColumn)) {
		return fmt.Errorf("filago/data: assign tenant: %w", err)
	}
	return nil
}
