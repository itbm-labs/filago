package filago

import (
	"context"
	"strings"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/security"
)

const (
	// rootPageClaim is the Page claim of the page at the root of the panel, whose slug is empty.
	rootPageClaim = "_root"

	relationClaimPrefix = "relation:"
)

// signContextToken signs claims for the panel, user, session, and tenant of ctx. The token is
// empty when ctx has no panel, for example in a page that renders one table on its own.
func signContextToken(ctx context.Context, claims security.ContextClaims) (string, error) {
	panel, ok := CurrentPanel(ctx)
	if !ok || panel.signer == nil {
		return "", nil
	}
	return panel.signer.Sign(scopeClaims(ctx, panel, claims))
}

func scopeClaims(ctx context.Context, panel *Panel, claims security.ContextClaims) security.ContextClaims {
	claims.PanelID = panel.id
	claims.TenantID = CurrentTenantID(ctx)
	claims.SessionID = CurrentSessionID(ctx)
	claims.ExpiresAt = 0 // The signer sets the default lifetime.
	if user, ok := CurrentUser(ctx); ok {
		claims.UserID = user.FilagoID()
	}
	return claims
}

func signPageToken(ctx context.Context, page Page, operation string) (string, error) {
	slug := pageSlug(page)
	if slug == "" {
		slug = rootPageClaim
	}
	return signContextToken(ctx, security.ContextClaims{Page: slug, Operation: operation})
}

// relationClaim returns the Page claim for a relation manager of the record parentKey.
func relationClaim(relationKey, parentKey string) string {
	return relationClaimPrefix + relationKey + ":" + parentKey
}

func parseRelationClaim(claim string) (relationKey, parentKey string, ok bool) {
	rest, ok := strings.CutPrefix(claim, relationClaimPrefix)
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, ":")
}

// tokenTarget is what a context token gives access to: a resource, one of the relation
// managers of a record, or a page.
type tokenTarget struct {
	ctx      context.Context
	claims   security.ContextClaims
	resource RegisteredResource        // Nil for a page
	relation RegisteredRelationManager // Nil when the token is not for a relation manager
}

// openToken verifies token for the user, session, and tenant of r. It also checks that the
// user can still view the parent record that the token names.
func (p *Panel) openToken(r *web.Request, token string) (tokenTarget, error) {
	ctx := r.Context()
	user, ok := CurrentUser(ctx)
	if !ok {
		return tokenTarget{}, errForbidden
	}
	claims, err := p.signer.Verify(token, user.FilagoID(), CurrentSessionID(ctx), CurrentTenantID(ctx))
	if err != nil || claims.PanelID != p.id {
		return tokenTarget{}, errForbidden
	}
	target := tokenTarget{ctx: ctx, claims: claims}
	if claims.Resource == "" {
		return target, nil
	}

	res, ok := p.resourceMap[claims.Resource]
	if !ok {
		return tokenTarget{}, errPageNotFound
	}
	target.resource = res
	if target.ctx, err = p.withParentOf(ctx, res, claims.ParentKey); err != nil {
		return tokenTarget{}, err
	}
	relationKey, parentKey, ok := parseRelationClaim(claims.Page)
	if !ok {
		return target, nil
	}

	if target.relation, ok = res.RelationManagerByKey(relationKey); !ok {
		return tokenTarget{}, errPageNotFound
	}
	if !res.CanAccess(target.ctx, user, AbilityView, parentKey) {
		return tokenTarget{}, errForbidden
	}
	parent, err := res.LoadRecord(target.ctx, parentKey)
	if err != nil {
		return tokenTarget{}, err
	}
	canUpdate := res.CanAccess(target.ctx, user, AbilityUpdate, parentKey)
	target.ctx = withRelationParent(target.ctx, res.Slug(), parentKey, parent, canUpdate)
	if !target.relation.CanViewForParent(target.ctx, parent) {
		return tokenTarget{}, errForbidden
	}
	return target, nil
}

// source returns the table and records that the token is for, or nil for a page.
func (t tokenTarget) source() RecordSource {
	if t.relation != nil {
		return t.relation
	}
	if t.resource != nil {
		return t.resource
	}
	return nil
}

// table returns the source when the token was issued with its table.
func (t tokenTarget) table() (RecordSource, error) {
	source := t.source()
	if source == nil || t.claims.Operation != tableOperation {
		return nil, errForbidden
	}
	if t.relation == nil && !t.canAccess(AbilityViewAny, "") {
		return nil, errForbidden
	}
	return source, nil
}

func (t tokenTarget) canAccess(ability Ability, recordKey string) bool {
	user, ok := CurrentUser(t.ctx)
	return ok && t.resource.CanAccess(t.ctx, user, ability, recordKey)
}
