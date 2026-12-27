package filago

import (
	"context"
	"fmt"
	"strings"

	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// newEvalContext returns an EvalContext for op that carries the panel, tenant,
// user, locale, and panel services attached to ctx.
func newEvalContext(ctx context.Context, op string) *schema.EvalContext {
	ec := schema.NewEvalContext(ctx)
	ec.Operation = op
	ec.TenantID = CurrentTenantID(ctx)
	if p, ok := CurrentPanel(ctx); ok {
		ec.PanelID = p.id
		ec.Locale = p.locale
		ec.UploadStager = p.uploadStager
		ec.Translate = p.translateFunc()
		ec.LoadRelationshipOptions = p.relationshipOptionsLoader()
	}
	if u, ok := CurrentUser(ctx); ok {
		ec.UserID = u.FilagoID()
	}
	return ec
}

// relationshipOptionsLoader returns the function that loads the options of relationship
// fields. Rows of a repeater ask for the same options, so it runs each query once.
func (p *Panel) relationshipOptionsLoader() schema.RelationshipOptionsFunc {
	loaded := make(map[string][]wire.SelectOption)
	return func(ec *schema.EvalContext, query schema.RelationshipOptionsQuery) ([]wire.SelectOption, error) {
		user, ok := CurrentUser(ec.Ctx)
		if !ok {
			return nil, nil
		}
		cacheKey := fmt.Sprintf("%#v", query)
		if options, ok := loaded[cacheKey]; ok {
			return options, nil
		}
		res, err := p.relatedResource(query.Relation)
		if err != nil {
			return nil, err
		}
		options, err := res.LoadRelationshipOptions(ec.Ctx, user, query)
		if err != nil {
			return nil, err
		}
		loaded[cacheKey] = options
		return options, nil
	}
}

// relatedResource finds the resource for the name of a relationship, which is the slug of the
// resource or its singular form, for example "customer_group" for "customer-groups".
func (p *Panel) relatedResource(relation string) (RegisteredResource, error) {
	if res, ok := p.resourceMap[relation]; ok {
		return res, nil
	}
	normalize := func(name string) string {
		return naming.Singular(strings.ReplaceAll(strings.ToLower(strings.Trim(name, "/")), "_", "-"))
	}
	for _, res := range p.resources {
		if normalize(res.Slug()) == normalize(relation) {
			return res, nil
		}
	}
	return nil, fmt.Errorf("filago: relationship %q: panel %q has no resource with this slug", relation, p.id)
}
