package filago

import (
	"context"
	"fmt"

	"go.laravel.com/auth"

	"github.com/itbm-labs/filago/internal/report"
)

// ResourcePolicy enforces authorization across routes, nav items, inline cells, actions, and search.
type ResourcePolicy[T any] interface {
	ViewAny(ctx context.Context, user PanelUser) bool
	View(ctx context.Context, user PanelUser, record T) bool
	Create(ctx context.Context, user PanelUser) bool
	Update(ctx context.Context, user PanelUser, record T) bool
	Delete(ctx context.Context, user PanelUser, record T) bool
	Restore(ctx context.Context, user PanelUser, record T) bool
	ForceDelete(ctx context.Context, user PanelUser, record T) bool
	Reorder(ctx context.Context, user PanelUser) bool
}

// AllowAllPolicy is the permissive ResourcePolicy[T] used when StrictAuthorization is disabled.
type AllowAllPolicy[T any] struct{}

func (AllowAllPolicy[T]) ViewAny(context.Context, PanelUser) bool        { return true }
func (AllowAllPolicy[T]) View(context.Context, PanelUser, T) bool        { return true }
func (AllowAllPolicy[T]) Create(context.Context, PanelUser) bool         { return true }
func (AllowAllPolicy[T]) Update(context.Context, PanelUser, T) bool      { return true }
func (AllowAllPolicy[T]) Delete(context.Context, PanelUser, T) bool      { return true }
func (AllowAllPolicy[T]) Restore(context.Context, PanelUser, T) bool     { return true }
func (AllowAllPolicy[T]) ForceDelete(context.Context, PanelUser, T) bool { return true }
func (AllowAllPolicy[T]) Reorder(context.Context, PanelUser) bool        { return true }

// DenyAllPolicy denies every operation unless explicitly permitted; used automatically
// for resources without a Policy() when Panel.StrictAuthorization(true) is enabled.
type DenyAllPolicy[T any] struct{}

func (DenyAllPolicy[T]) ViewAny(context.Context, PanelUser) bool        { return false }
func (DenyAllPolicy[T]) View(context.Context, PanelUser, T) bool        { return false }
func (DenyAllPolicy[T]) Create(context.Context, PanelUser) bool         { return false }
func (DenyAllPolicy[T]) Update(context.Context, PanelUser, T) bool      { return false }
func (DenyAllPolicy[T]) Delete(context.Context, PanelUser, T) bool      { return false }
func (DenyAllPolicy[T]) Restore(context.Context, PanelUser, T) bool     { return false }
func (DenyAllPolicy[T]) ForceDelete(context.Context, PanelUser, T) bool { return false }
func (DenyAllPolicy[T]) Reorder(context.Context, PanelUser) bool        { return false }

// AbilityPolicy bridges Laravel Go's go.laravel.com/auth.Ability[U] functions to ResourcePolicy[T].
// A field that is nil permits the operation, or denies it when Panel.StrictAuthorization is on.
type AbilityPolicy[U any, T any] struct {
	UnwrapUser    func(user PanelUser) *U
	ViewAnyFn     func() auth.Ability[U]
	ViewFn        func(record T) auth.Ability[U]
	CreateFn      func() auth.Ability[U]
	UpdateFn      func(record T) auth.Ability[U]
	DeleteFn      func(record T) auth.Ability[U]
	RestoreFn     func(record T) auth.Ability[U]
	ForceDeleteFn func(record T) auth.Ability[U]
	ReorderFn     func() auth.Ability[U]

	strict bool
}

// strictPolicy is implemented by policies that can deny the operations that they do not define.
type strictPolicy[T any] interface {
	strictCopy() ResourcePolicy[T]
}

func (p AbilityPolicy[U, T]) strictCopy() ResourcePolicy[T] {
	p.strict = true
	return p
}

func (p AbilityPolicy[U, T]) ViewAny(ctx context.Context, u PanelUser) bool {
	return p.allows(ctx, u, p.ViewAnyFn)
}
func (p AbilityPolicy[U, T]) View(ctx context.Context, u PanelUser, r T) bool {
	return p.allowsRecord(ctx, u, p.ViewFn, r)
}
func (p AbilityPolicy[U, T]) Create(ctx context.Context, u PanelUser) bool {
	return p.allows(ctx, u, p.CreateFn)
}
func (p AbilityPolicy[U, T]) Update(ctx context.Context, u PanelUser, r T) bool {
	return p.allowsRecord(ctx, u, p.UpdateFn, r)
}
func (p AbilityPolicy[U, T]) Delete(ctx context.Context, u PanelUser, r T) bool {
	return p.allowsRecord(ctx, u, p.DeleteFn, r)
}
func (p AbilityPolicy[U, T]) Restore(ctx context.Context, u PanelUser, r T) bool {
	return p.allowsRecord(ctx, u, p.RestoreFn, r)
}
func (p AbilityPolicy[U, T]) ForceDelete(ctx context.Context, u PanelUser, r T) bool {
	return p.allowsRecord(ctx, u, p.ForceDeleteFn, r)
}
func (p AbilityPolicy[U, T]) Reorder(ctx context.Context, u PanelUser) bool {
	return p.allows(ctx, u, p.ReorderFn)
}

func (p AbilityPolicy[U, T]) allows(ctx context.Context, user PanelUser, ability func() auth.Ability[U]) bool {
	if ability == nil {
		return !p.strict
	}
	return p.check(ctx, user, ability())
}

func (p AbilityPolicy[U, T]) allowsRecord(ctx context.Context, user PanelUser, ability func(T) auth.Ability[U], record T) bool {
	if ability == nil {
		return !p.strict
	}
	return p.check(ctx, user, ability(record))
}

func (p AbilityPolicy[U, T]) check(ctx context.Context, user PanelUser, ability auth.Ability[U]) bool {
	if ability == nil {
		return !p.strict
	}
	if p.UnwrapUser == nil {
		return false
	}
	u := p.UnwrapUser(user)
	if u == nil {
		return false
	}
	ok, err := auth.Allows(ctx, u, ability)
	if err != nil {
		report.Error(ctx, fmt.Errorf("filago: check policy: %w", err))
		return false
	}
	return ok
}
