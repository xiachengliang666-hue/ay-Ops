package pricemonitor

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

const maxJSONBody = int64(64 << 10)

// Handler binds HTTP requests to Service and writes the audit trail. Price
// monitoring belongs to the product catalogue, so product.view / product.write
// apply.
type Handler struct {
	Svc   *Service
	DB    *gorm.DB // permission principal lookup only
	OpLog *operationlog.Service
}

func (h *Handler) authorize(c *gin.Context, permission string) (int64, *adminperm.Principal, bool) {
	if h == nil || h.Svc == nil || h.DB == nil {
		response.Fail(c, 500, response.CodeInternalError, "price monitoring unavailable")
		return 0, nil, false
	}
	p, err := adminperm.LoadPrincipal(c, h.DB)
	if err != nil || p == nil || !p.Can(permission) || (permission == adminperm.PermProductWrite && p.IsReadonly()) {
		response.Fail(c, 403, response.CodeForbidden, "price monitoring permission denied")
		return 0, nil, false
	}
	tid, err := adminperm.TenantIDFromGin(c)
	if err != nil {
		response.Fail(c, 403, response.CodeForbidden, "tenant context missing")
		return 0, nil, false
	}
	return tid, p, true
}

func (h *Handler) ListMonitors(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	f := MonitorFilter{Keyword: c.Query("keyword"), Status: strings.TrimSpace(c.Query("status")), Platform: c.Query("platform")}
	rows, total, page, err := h.Svc.ListMonitors(c.Request.Context(), tid, f, pageFromQuery(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, pagedBody(rows, total, page))
}

func (h *Handler) GetMonitor(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	days, _ := strconv.Atoi(strings.TrimSpace(c.Query("days")))
	row, err := h.Svc.GetMonitor(c.Request.Context(), tid, id, days)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, row)
}

func (h *Handler) CreateMonitor(c *gin.Context) {
	tid, p, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	var in CreateInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, alerts, err := h.Svc.CreateMonitor(c.Request.Context(), tid, actorID(p), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "price_monitor.create", "price_monitor", row.ID.String())
	response.OK(c, gin.H{"monitor": row, "alertsCreated": alerts})
}

func (h *Handler) UpdateMonitor(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in UpdateInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, err := h.Svc.UpdateMonitor(c.Request.Context(), tid, id, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "price_monitor.update", "price_monitor", row.ID.String())
	response.OK(c, row)
}

func (h *Handler) DeleteMonitor(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.Svc.DeleteMonitor(c.Request.Context(), tid, id); err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "price_monitor.delete", "price_monitor", id.String())
	response.OK(c, gin.H{"id": id})
}

func (h *Handler) RecordPoints(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in RecordInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	res, err := h.Svc.RecordPoints(c.Request.Context(), tid, id, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "price_monitor.record", "price_monitor", id.String())
	response.OK(c, res)
}

func (h *Handler) ListComparisons(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	var standardID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("standardProductId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			response.Fail(c, 400, response.CodeBadRequest, ErrInvalid.Error())
			return
		}
		standardID = &id
	}
	days, _ := strconv.Atoi(strings.TrimSpace(c.Query("days")))
	rows, err := h.Svc.Comparisons(c.Request.Context(), tid, standardID, days)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, gin.H{"list": rows})
}

func (h *Handler) SaveGuide(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in GuideInput
	if err := httpapi.BindStrictJSON(c, &in, maxJSONBody); err != nil {
		response.Fail(c, 400, response.CodeBadRequest, "invalid json body")
		return
	}
	row, alerts, err := h.Svc.SaveGuide(c.Request.Context(), tid, id, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "price_monitor.guide.save", "price_guide", id.String())
	response.OK(c, gin.H{"comparison": row, "alertsCreated": alerts})
}

func (h *Handler) ListAlerts(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	rows, total, page, err := h.Svc.ListAlerts(c.Request.Context(), tid, strings.TrimSpace(c.Query("status")), pageFromQuery(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, pagedBody(rows, total, page))
}

func (h *Handler) AcknowledgeAlert(c *gin.Context) {
	tid, p, ok := h.authorize(c, adminperm.PermProductWrite)
	if !ok {
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	row, err := h.Svc.AcknowledgeAlert(c.Request.Context(), tid, actorID(p), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.audit(c, tid, "price_monitor.alert.acknowledge", "price_alert", id.String())
	response.OK(c, row)
}

func (h *Handler) Summary(c *gin.Context) {
	tid, _, ok := h.authorize(c, adminperm.PermProductView)
	if !ok {
		return
	}
	row, err := h.Svc.Summary(c.Request.Context(), tid)
	if err != nil {
		h.fail(c, err)
		return
	}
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
	case errors.Is(err, ErrMonitorAbsent), errors.Is(err, ErrProductAbsent), errors.Is(err, ErrStandardAbsent), errors.Is(err, ErrAlertAbsent):
		response.Fail(c, 404, response.CodeNotFound, err.Error())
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
