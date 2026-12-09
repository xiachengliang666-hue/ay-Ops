package productmigration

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

const maxJSONBody = int64(32 << 10)

// Handler binds HTTP requests to Service and writes the audit trail. Product
// migration belongs to the product catalogue, so product.view / product.write
// apply.
type Handler struct {
	Svc   *Service
	DB    *gorm.DB // permission principal lookup only
	OpLog *operationlog.Service
}

func (h *Handler) authorize(c *gin.Context, permission string) (int64, *adminperm.Principal, bool) {
	if h == nil || h.Svc == nil || h.DB == nil {
		response.Fail(c, 500, response.CodeInternalError, "product migration unavailable")
		return 0, nil, false
	}
	p, err := adminperm.LoadPrincipal(c, h.DB)
	if err != nil || p == nil || !p.Can(permission) || (permission == adminperm.PermProductWrite && p.IsReadonly()) {
		response.Fail(c, 403, response.CodeForbidden, "product migration permission denied")
		return 0, nil, false
	}
	tid, err := adminperm.TenantIDFromGin(c)
	if err != nil {
		response.Fail(c, 403, response.CodeForbidden, "tenant context missing")
		return 0, nil, false
	}
	return tid, p, true
}

func (h *Handler) Options(c *gin.Context) {
	if _, _, ok := h.authorize(c, adminperm.PermProductView); !ok {
		return
	}
	response.OK(c, h.Svc.Options())
}

func (h *Handler) List(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(strings.TrimSpace(c.Query("page")))
	size, _ := strconv.Atoi(strings.TrimSpace(c.Query("pageSize")))
	rows, total, pg, err := h.Svc.ListTasks(c.Request.Context(), tid, Page{Page: page, PageSize: size})
	if err != nil {
		h.fail(c, err)
		return
	}
	pages := 0
	if total > 0 {
		pages = int((total + int64(pg.PageSize) - 1) / int64(pg.PageSize))
	}
	if rows == nil {
		rows = []Task{}
	}
	response.OK(c, gin.H{"list": rows, "pagination": gin.H{"page": pg.Page, "pageSize": pg.PageSize, "total": total, "totalPages": pages}})
}

func (h *Handler) Get(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	row, err := h.Svc.GetTask(c.Request.Context(), tid, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, row)
}

func (h *Handler) Create(c *gin.Context) {
	tid, p, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	var in CreateInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, err := h.Svc.CreateTask(c.Request.Context(), tid, actorID(p), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "product_migration.create", row.ID.String())
	response.OK(c, row)
}

func (h *Handler) Convert(c *gin.Context) {
	h.step(c, "product_migration.convert", func(c *gin.Context, tid int64, id uuid.UUID) (*TaskDetail, error) {
		return h.Svc.Convert(c.Request.Context(), tid, id)
	})
}

func (h *Handler) Validate(c *gin.Context) {
	h.step(c, "product_migration.validate", func(c *gin.Context, tid int64, id uuid.UUID) (*TaskDetail, error) {
		return h.Svc.Validate(c.Request.Context(), tid, id)
	})
}

func (h *Handler) Publish(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in PublishInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, err := h.Svc.Publish(c.Request.Context(), tid, id, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "product_migration.publish", id.String())
	response.OK(c, row)
}

func (h *Handler) step(c *gin.Context, action string, fn func(*gin.Context, int64, uuid.UUID) (*TaskDetail, error)) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	row, err := fn(c, tid, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, action, id.String())
	response.OK(c, row)
}

func (h *Handler) audit(c *gin.Context, tid int64, action, resourceID string) {
	if h.OpLog == nil {
		return
	}
	_ = h.OpLog.Write(c, operationlog.WriteOpts{TenantID: tid, Action: action, Resource: "product_migration", ResourceID: resourceID, Permission: adminperm.PermProductWrite, Status: "success"})
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		response.Fail(c, 400, response.CodeBadRequest, err.Error())
	case errors.Is(err, ErrTaskAbsent), errors.Is(err, ErrStandardAbsent):
		response.Fail(c, 404, response.CodeNotFound, err.Error())
	case errors.Is(err, ErrState):
		response.Fail(c, 409, response.CodeConflict, err.Error())
	case errors.Is(err, ErrPublisherUnavailable):
		response.Fail(c, 503, response.CodeInternalError, err.Error())
	default:
		response.HandleError(c, err)
	}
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
