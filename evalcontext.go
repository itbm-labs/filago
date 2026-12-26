package filago

import (
	"context"

	"github.com/itbm-labs/filago/schema"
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
