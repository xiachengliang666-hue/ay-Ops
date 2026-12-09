package standardproduct

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/operationlog"
	"github.com/trademind-ai/trademind/backend/internal/pkg/adminperm"
	"github.com/trademind-ai/trademind/backend/internal/pkg/httpapi"
	"github.com/trademind-ai/trademind/backend/internal/pkg/response"
	"gorm.io/gorm"
)

const maxJSONBody = int64(16 << 10)

// Handler binds HTTP requests to Service and writes the audit trail.
// Standard products belong to the product catalogue, so the existing
// product.view / product.write permissions apply.
type Handler struct {
	Svc   *Service
	DB    *gorm.DB // permission principal lookup only
	OpLog *operationlog.Service
}

type attachInput struct {
	ProductID uuid.UUID `json:"productId"`
}

func (h *Handler) authorize(c *gin.Context, permission string) (int64, *adminperm.Principal, bool) {
	if h == nil || h.Svc == nil || h.DB == nil {
		response.Fail(c, 500, response.CodeInternalError, "standard products unavailable")
		return 0, nil, false
	}
	p, err := adminperm.LoadPrincipal(c, h.DB)
	if err != nil || p == nil || !p.Can(permission) || (permission == adminperm.PermProductWrite && p.IsReadonly()) {
		response.Fail(c, 403, response.CodeForbidden, "standard product permission denied")
		return 0, nil, false
	}
	tid, err := adminperm.TenantIDFromGin(c)
	if err != nil {
		response.Fail(c, 403, response.CodeForbidden, "tenant context missing")
		return 0, nil, false
	}
	return tid, p, true
}

func (h *Handler) ListStandardProducts(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	rows, total, page, err := h.Svc.ListStandardProducts(c.Request.Context(), tid, c.Query("keyword"), pageFromQuery(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, pagedBody(rows, total, page))
}

func (h *Handler) GetStandardProduct(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	row, err := h.Svc.GetStandardProduct(c.Request.Context(), tid, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, row)
}

func (h *Handler) CreateStandardProduct(c *gin.Context) {
	tid, p, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	var in CreateInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, err := h.Svc.CreateStandardProduct(c.Request.Context(), tid, actorID(p), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "standard_product.create", "standard_product", row.ID.String())
	response.OK(c, row)
}

func (h *Handler) AttachProduct(c *gin.Context) {
	tid, p, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in attachInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, err := h.Svc.AttachProduct(c.Request.Context(), tid, actorID(p), id, in.ProductID)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "standard_product.attach", "standard_product_link", row.ID.String())
	response.OK(c, row)
}

func (h *Handler) ListLinks(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	rows, total, page, err := h.Svc.ListLinks(c.Request.Context(), tid, c.Query("status"), pageFromQuery(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, pagedBody(rows, total, page))
}

func (h *Handler) ListUnlinkedProducts(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))
	rows, err := h.Svc.ListUnlinkedProducts(c.Request.Context(), tid, limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, gin.H{"list": rows})
}

func (h *Handler) RunMatching(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	var in RunInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	result, err := h.Svc.RunMatching(c.Request.Context(), tid, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "standard_product.match_run", "standard_product_link", "")
	response.OK(c, result)
}

func (h *Handler) ConfirmLink(c *gin.Context) {
	h.review(c, "standard_product.link.confirm", h.confirm)
}

func (h *Handler) RejectLink(c *gin.Context) {
	h.review(c, "standard_product.link.reject", h.reject)
}

func (h *Handler) confirm(c *gin.Context, tid int64, p *adminperm.Principal, id uuid.UUID) (*LinkView, error) {
	return h.Svc.ConfirmLink(c.Request.Context(), tid, actorID(p), id)
}

func (h *Handler) reject(c *gin.Context, tid int64, p *adminperm.Principal, id uuid.UUID) (*LinkView, error) {
	return h.Svc.RejectLink(c.Request.Context(), tid, actorID(p), id)
}

func (h *Handler) review(c *gin.Context, action string, fn func(*gin.Context, int64, *adminperm.Principal, uuid.UUID) (*LinkView, error)) {
	tid, p, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	row, err := fn(c, tid, p, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, action, "standard_product_link", row.ID.String())
	response.OK(c, row)
}

func (h *Handler) audit(c *gin.Context, tid int64, action, resource, resourceID string) {
	if h.OpLog == nil {
		return
	}
	_ = h.OpLog.Write(c, operationlog.WriteOpts{TenantID: tid, Action: action, Resource: resource, ResourceID: resourceID, Permission: adminperm.PermProductWrite, Status: "success"})
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		response.Fail(c, 400, response.CodeBadRequest, err.Error())
	case errors.Is(err, ErrProductAbsent), errors.Is(err, ErrStandardAbsent), errors.Is(err, ErrLinkAbsent):
		response.Fail(c, 404, response.CodeNotFound, err.Error())
	case errors.Is(err, ErrConflict), errors.Is(err, ErrLinkStateLocked):
		response.Fail(c, 409, response.CodeConflict, err.Error())
	default:
		response.HandleError(c, err)
	}
}

func pagedBody[T any](rows []T, total int64, page Page) gin.H {
	if rows == nil {
		rows = []T{}
	}
	pages := 0
	if total > 0 {
		pages = int((total + int64(page.PageSize) - 1) / int64(page.PageSize))
	}
	return gin.H{
		"list": rows,
		"pagination": gin.H{
			"page": page.Page, "pageSize": page.PageSize, "total": total, "totalPages": pages,
		},
	}
}

func pageFromQuery(c *gin.Context) Page {
	page, _ := strconv.Atoi(strings.TrimSpace(c.Query("page")))
	size, _ := strconv.Atoi(strings.TrimSpace(c.Query("pageSize")))
	return Page{Page: page, PageSize: size}
}

func idParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil || id == uuid.Nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func actorID(p *adminperm.Principal) *uuid.UUID {
	if p == nil || p.UserID == uuid.Nil {
		return nil
	}
	id := p.UserID
	return &id
}
