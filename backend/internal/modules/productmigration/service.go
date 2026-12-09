package productmigration

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"gorm.io/datatypes"
)

// Domain errors. Handlers map them to HTTP status codes.
var (
	ErrInvalid              = errors.New("invalid product migration request")
	ErrTaskAbsent           = errors.New("migration task not found")
	ErrStandardAbsent       = errors.New("standard product not found")
	ErrState                = errors.New("migration task state does not allow this action")
	ErrPublisherUnavailable = errors.New("migration publisher unavailable")
)

const (
	maxItemsPerTask = 50
	minMarkupPct    = -50.0
	maxMarkupPct    = 100.0
	defaultPage     = 20
	maxPage         = 100
)

// Service orchestrates standardize → convert → validate → publish.
type Service struct {
	Repo Repository
	// Publisher is nil by default so publishing fails closed.
	Publisher Publisher
	Now       func() time.Time
}

func (s *Service) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Page is a 1-based page request.
type Page struct{ Page, PageSize int }

func (p Page) normalize() Page {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = defaultPage
	}
	if p.PageSize > maxPage {
		p.PageSize = maxPage
	}
	return p
}

// CreateInput selects what to move and where.
type CreateInput struct {
	Name               string      `json:"name"`
	SourcePlatform     string      `json:"sourcePlatform"`
	TargetPlatform     string      `json:"targetPlatform"`
	StandardProductIDs []uuid.UUID `json:"standardProductIds"`
	PriceMarkupPct     float64     `json:"priceMarkupPct"`
}

// PublishInput must confirm that the user reviewed the validated items.
type PublishInput struct {
	Confirm bool `json:"confirm"`
}

// ItemView adds display references to an item.
type ItemView struct {
	Item
	StandardCode string `json:"standardCode,omitempty"`
	StandardName string `json:"standardName,omitempty"`
	SourceTitle  string `json:"sourceTitle,omitempty"`
}

// RulesView describes the target rules applied to a task.
type RulesView struct {
	Version       string   `json:"version"`
	TitleMax      int      `json:"titleMax"`
	MinImages     int      `json:"minImages"`
	RequiredAttrs []string `json:"requiredAttrs"`
}

// TaskDetail is a task with its items.
type TaskDetail struct {
	Task
	Rules RulesView  `json:"rules"`
	Items []ItemView `json:"items"`
}

// Options lists what the UI may offer.
type Options struct {
	Platforms []string `json:"platforms"`
	Mode      string   `json:"mode"`
	Rules     string   `json:"rulesVersion"`
	Publish   bool     `json:"publishAvailable"`
}

// Options reports supported platforms and whether publishing can run.
func (s *Service) Options() Options {
	o := Options{Platforms: Platforms(), Mode: ModeSimulated, Rules: RulesVersion}
	if s != nil && s.Publisher != nil {
		o.Mode, o.Publish = s.Publisher.Mode(), true
	}
	return o
}

func canonicalPlatform(source string) string {
	switch s := strings.ToLower(strings.TrimSpace(source)); s {
	case "pdd":
		return "pinduoduo"
	case "taobao_tmall", "tmall":
		return "taobao"
	default:
		return s
	}
}

func toJSON(v any) datatypes.JSON {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return datatypes.JSON(raw)
}

func readIssues(raw datatypes.JSON) []Issue {
	var out []Issue
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func readConverted(raw datatypes.JSON) (Converted, bool) {
	var c Converted
	if len(raw) == 0 || json.Unmarshal(raw, &c) != nil {
		return c, false
	}
	return c, true
}

func absentOr(err, absent error) error {
	if errors.Is(err, ErrNotFound) {
		return absent
	}
	return err
}

// CreateTask builds a task with one item per standard product. Standard
// products with no listing on the source platform become blocked items.
func (s *Service) CreateTask(ctx context.Context, tenantID int64, actor *uuid.UUID, in CreateInput) (*TaskDetail, error) {
	source, target := strings.ToLower(strings.TrimSpace(in.SourcePlatform)), strings.ToLower(strings.TrimSpace(in.TargetPlatform))
	name := strings.TrimSpace(in.Name)
	if _, ok := RulesFor(source); !ok || source == target {
		return nil, ErrInvalid
	}
	if _, ok := RulesFor(target); !ok {
		return nil, ErrInvalid
	}
	if utf8.RuneCountInString(name) > 128 || math.IsNaN(in.PriceMarkupPct) || in.PriceMarkupPct < minMarkupPct || in.PriceMarkupPct > maxMarkupPct {
		return nil, ErrInvalid
	}
	ids := dedupe(in.StandardProductIDs)
	if len(ids) == 0 || len(ids) > maxItemsPerTask {
		return nil, ErrInvalid
	}
	standards, err := s.Repo.StandardsByIDs(ctx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, ok := standards[id]; !ok {
			return nil, ErrStandardAbsent
		}
	}
	linked, err := s.Repo.LinkedProducts(ctx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	sourceOf := map[uuid.UUID]uuid.UUID{}
	targetOf := map[uuid.UUID]uuid.UUID{}
	for _, l := range linked {
		switch canonicalPlatform(l.Source) {
		case source:
			if _, ok := sourceOf[l.StandardProductID]; !ok {
				sourceOf[l.StandardProductID] = l.ProductID
			}
		case target:
			if _, ok := targetOf[l.StandardProductID]; !ok {
				targetOf[l.StandardProductID] = l.ProductID
			}
		}
	}

	task := &Task{
		TenantID: tenantID, Name: name, SourcePlatform: source, TargetPlatform: target, Status: TaskDraft,
		Mode: ModeSimulated, PriceMarkupPct: round2(in.PriceMarkupPct), TotalCount: len(ids), CreatedBy: actor,
	}
	items := make([]Item, 0, len(ids))
	for _, id := range ids {
		it := Item{TenantID: tenantID, StandardProductID: id, Status: ItemPending}
		var issues []Issue
		if pid, ok := sourceOf[id]; ok {
			p := pid
			it.SourceProductID = &p
		} else {
			it.Status = ItemBlocked
			issues = append(issues, Issue{Code: "source_missing", Severity: SeverityError, Phase: PhaseConvert, Params: map[string]any{"platform": source}})
		}
		if pid, ok := targetOf[id]; ok {
			p := pid
			it.TargetProductID = &p
			issues = append(issues, Issue{Code: "already_on_target", Severity: SeverityWarning, Phase: PhaseConvert, Params: map[string]any{"platform": target}})
		}
		it.Issues = toJSON(issues)
		items = append(items, it)
	}
	recount(task, items)
	if err := s.Repo.CreateTask(ctx, task, items); err != nil {
		return nil, err
	}
	return s.detail(ctx, tenantID, task)
}

func dedupe(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]struct{}{}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// recount derives task counters from its items.
func recount(task *Task, items []Item) {
	task.TotalCount = len(items)
	task.ReadyCount, task.BlockedCount, task.SuccessCount, task.FailedCount = 0, 0, 0, 0
	for _, it := range items {
		switch it.Status {
		case ItemReady:
			task.ReadyCount++
		case ItemBlocked:
			task.BlockedCount++
		case ItemPublished:
			task.SuccessCount++
		case ItemFailed:
			task.FailedCount++
		}
	}
}

// Convert standardizes each source product and maps it to the target shape.
// It may be repeated until the task is completed.
func (s *Service) Convert(ctx context.Context, tenantID int64, id uuid.UUID) (*TaskDetail, error) {
	task, items, err := s.load(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if task.Status == TaskPublishing || task.Status == TaskCompleted {
		return nil, ErrState
	}
	rules, _ := RulesFor(task.TargetPlatform)
	products, standards, err := s.sources(ctx, tenantID, items)
	if err != nil {
		return nil, err
	}
	for i := range items {
		it := &items[i]
		keep := withoutPhase(withoutPhase(readIssues(it.Issues), PhaseConvert), PhaseValidate)
		var issues []Issue
		if it.SourceProductID == nil {
			it.Status, it.Converted = ItemBlocked, nil
			issues = append(issues, Issue{Code: "source_missing", Severity: SeverityError, Phase: PhaseConvert, Params: map[string]any{"platform": task.SourcePlatform}})
		} else if p, ok := products[*it.SourceProductID]; !ok {
			it.Status, it.Converted = ItemBlocked, nil
			issues = append(issues, Issue{Code: "source_missing", Severity: SeverityError, Phase: PhaseConvert, Params: map[string]any{"platform": task.SourcePlatform}})
		} else {
			conv, convIssues := convertProduct(p, standards[it.StandardProductID].Name, rules, task.PriceMarkupPct)
			it.Converted, it.Status = toJSON(conv), ItemConverted
			issues = append(issues, convIssues...)
		}
		if it.TargetProductID != nil {
			issues = append(issues, Issue{Code: "already_on_target", Severity: SeverityWarning, Phase: PhaseConvert, Params: map[string]any{"platform": task.TargetPlatform}})
		}
		it.Issues = toJSON(append(keep, issues...))
		it.Result = nil
		if hasError(issues) {
			it.Status = ItemBlocked
		}
	}
	now := s.now()
	task.Status, task.ConvertedAt, task.ValidatedAt = TaskConverted, &now, nil
	recount(task, items)
	return s.persist(ctx, tenantID, task, items)
}

// Validate checks every converted item against the target platform rules.
func (s *Service) Validate(ctx context.Context, tenantID int64, id uuid.UUID) (*TaskDetail, error) {
	task, items, err := s.load(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskConverted && task.Status != TaskValidated {
		return nil, ErrState
	}
	rules, _ := RulesFor(task.TargetPlatform)
	for i := range items {
		it := &items[i]
		issues := withoutPhase(readIssues(it.Issues), PhaseValidate)
		if conv, ok := readConverted(it.Converted); ok {
			issues = append(issues, validateConverted(conv, rules)...)
		}
		it.Issues = toJSON(issues)
		if hasError(issues) || len(it.Converted) == 0 {
			it.Status = ItemBlocked
		} else {
			it.Status = ItemReady
		}
	}
	now := s.now()
	task.Status, task.ValidatedAt = TaskValidated, &now
	recount(task, items)
	return s.persist(ctx, tenantID, task, items)
}

// Publish sends ready items through the publisher. With the simulated
// publisher nothing leaves the system. It runs once per task.
func (s *Service) Publish(ctx context.Context, tenantID int64, id uuid.UUID, in PublishInput) (*TaskDetail, error) {
	if s.Publisher == nil {
		return nil, ErrPublisherUnavailable
	}
	if !in.Confirm {
		return nil, ErrInvalid
	}
	task, items, err := s.load(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskValidated || task.ReadyCount == 0 {
		return nil, ErrState
	}
	claimed, err := s.Repo.ClaimTask(ctx, tenantID, id, []string{TaskValidated}, TaskPublishing)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, ErrState
	}
	for i := range items {
		it := &items[i]
		if it.Status != ItemReady {
			continue
		}
		conv, ok := readConverted(it.Converted)
		if !ok {
			it.Status = ItemFailed
			it.Result = toJSON(map[string]any{"code": "converted_missing", "mode": s.Publisher.Mode()})
			continue
		}
		res := s.Publisher.Publish(ctx, PublishRequest{TenantID: tenantID, ItemID: it.ID, Platform: task.TargetPlatform, Converted: conv})
		result := map[string]any{"code": res.Code, "mode": s.Publisher.Mode(), "simulated": s.Publisher.Mode() == ModeSimulated}
		if len(res.Params) > 0 {
			result["params"] = res.Params
		}
		if res.ExternalRef != "" {
			result["externalRef"] = res.ExternalRef
		}
		it.Result = toJSON(result)
		if res.OK {
			it.Status = ItemPublished
		} else {
			it.Status = ItemFailed
			it.Issues = toJSON(append(readIssues(it.Issues), Issue{Code: res.Code, Severity: SeverityError, Phase: PhasePublish, Params: res.Params}))
		}
	}
	now := s.now()
	task.Status, task.PublishedAt, task.Mode = TaskCompleted, &now, s.Publisher.Mode()
	recount(task, items)
	detail, err := s.persist(ctx, tenantID, task, items)
	if err != nil {
		// Best effort: let the user retry instead of leaving a stuck task.
		_, _ = s.Repo.ClaimTask(ctx, tenantID, id, []string{TaskPublishing}, TaskValidated)
		return nil, err
	}
	return detail, nil
}

// GetTask returns a task with its items.
func (s *Service) GetTask(ctx context.Context, tenantID int64, id uuid.UUID) (*TaskDetail, error) {
	task, err := s.Repo.GetTask(ctx, tenantID, id)
	if err != nil {
		return nil, absentOr(err, ErrTaskAbsent)
	}
	return s.detail(ctx, tenantID, task)
}

// ListTasks returns a page of tasks without items.
func (s *Service) ListTasks(ctx context.Context, tenantID int64, page Page) ([]Task, int64, Page, error) {
	page = page.normalize()
	rows, total, err := s.Repo.ListTasks(ctx, tenantID, (page.Page-1)*page.PageSize, page.PageSize)
	return rows, total, page, err
}

func (s *Service) load(ctx context.Context, tenantID int64, id uuid.UUID) (*Task, []Item, error) {
	task, err := s.Repo.GetTask(ctx, tenantID, id)
	if err != nil {
		return nil, nil, absentOr(err, ErrTaskAbsent)
	}
	items, err := s.Repo.ListItems(ctx, tenantID, id)
	if err != nil {
		return nil, nil, err
	}
	return task, items, nil
}

func (s *Service) sources(ctx context.Context, tenantID int64, items []Item) (map[uuid.UUID]product.Product, map[uuid.UUID]StandardBrief, error) {
	productIDs := make([]uuid.UUID, 0, len(items))
	standardIDs := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		standardIDs = append(standardIDs, it.StandardProductID)
		if it.SourceProductID != nil {
			productIDs = append(productIDs, *it.SourceProductID)
		}
	}
	products, err := s.Repo.ProductsWithDetail(ctx, tenantID, productIDs)
	if err != nil {
		return nil, nil, err
	}
	standards, err := s.Repo.StandardsByIDs(ctx, tenantID, standardIDs)
	if err != nil {
		return nil, nil, err
	}
	return products, standards, nil
}

func (s *Service) persist(ctx context.Context, tenantID int64, task *Task, items []Item) (*TaskDetail, error) {
	if err := s.Repo.SaveItems(ctx, items); err != nil {
		return nil, absentOr(err, ErrTaskAbsent)
	}
	if err := s.Repo.SaveTask(ctx, task); err != nil {
		return nil, absentOr(err, ErrTaskAbsent)
	}
	return s.detailWith(ctx, tenantID, task, items)
}

func (s *Service) detail(ctx context.Context, tenantID int64, task *Task) (*TaskDetail, error) {
	items, err := s.Repo.ListItems(ctx, tenantID, task.ID)
	if err != nil {
		return nil, err
	}
	return s.detailWith(ctx, tenantID, task, items)
}

func (s *Service) detailWith(ctx context.Context, tenantID int64, task *Task, items []Item) (*TaskDetail, error) {
	products, standards, err := s.sources(ctx, tenantID, items)
	if err != nil {
		return nil, err
	}
	views := make([]ItemView, 0, len(items))
	for _, it := range items {
		v := ItemView{Item: it}
		if st, ok := standards[it.StandardProductID]; ok {
			v.StandardCode, v.StandardName = st.Code, st.Name
		}
		if it.SourceProductID != nil {
			v.SourceTitle = products[*it.SourceProductID].Title
		}
		views = append(views, v)
	}
	rules, _ := RulesFor(task.TargetPlatform)
	return &TaskDetail{
		Task:  *task,
		Rules: RulesView{Version: RulesVersion, TitleMax: rules.TitleMax, MinImages: rules.MinImages, RequiredAttrs: append([]string{}, rules.RequiredAttrs...)},
		Items: views,
	}, nil
}
