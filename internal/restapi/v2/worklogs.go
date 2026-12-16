package v2

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"windshift/internal/models"
	"windshift/internal/repository"
	"windshift/internal/services"
)

func registerWorklogRoutes(builder *routeBuilder, deps Deps) {
	builder.RawResponse[services.WorklogAggregate](http.MethodGet, "/time/worklogs/aggregate", http.StatusOK, "application/json", AuthAuthenticated, []string{"time:read"}, aggregateWorklogs(deps))
	builder.Read("/time/holidays", AuthAuthenticated, []string{"time:read"}, listHolidays(deps))
	builder.Page("/time/worklogs", AuthAuthenticated, []string{"time:read"}, listWorklogs(deps))
	builder.Read("/time/worklogs/{worklog_id}", AuthAuthenticated, []string{"time:read"}, getWorklog(deps))
	builder.JSON(http.MethodPost, "/time/worklogs", http.StatusCreated, false, AuthAuthenticated, []string{"time:write"}, createWorklog(deps))
	builder.JSON(http.MethodPost, "/time/worklogs/bulk", http.StatusCreated, false, AuthAuthenticated, []string{"time:write"}, createWorklogsBulk(deps))
	builder.JSON(http.MethodPatch, "/time/worklogs/{worklog_id}", http.StatusOK, true, AuthAuthenticated, []string{"time:write"}, updateWorklog(deps))
	builder.Command(http.MethodDelete, "/time/worklogs/{worklog_id}", AuthAuthenticated, []string{"time:delete"}, deleteWorklog(deps))
	builder.Page("/items/{item_id}/worklogs", AuthAuthenticated, []string{"time:read"}, listItemWorklogs(deps))
	builder.Page("/time/projects/{project_id}/worklogs", AuthAuthenticated, []string{"time:read"}, listProjectWorklogs(deps))
}

type worklogCreateRequest struct {
	ProjectID       int    `json:"project_id"`
	ItemID          *int   `json:"item_id"`
	Description     string `json:"description"`
	Date            string `json:"date"`
	Duration        string `json:"duration"`
	DurationMinutes int    `json:"duration_minutes"`
	StartTime       string `json:"start_time"`
	EndTime         string `json:"end_time"`
	Timezone        string `json:"timezone"`
	// Import is the admin-only backfill of a worklog from another system (see worklogImportRequest).
	Import *worklogImportRequest `json:"import"`
}

// worklogImportRequest books a worklog for another user with the source system's timestamps and an entry of up to
// seven days. System administrators only; the caller's own booking rights are not checked and nothing is announced.
type worklogImportRequest struct {
	UserID    *int       `json:"user_id"`
	CreatedAt *time.Time `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at"`
}

func (i *worklogImportRequest) service() services.WorklogImportInput {
	out := services.WorklogImportInput{UserID: i.UserID}
	if i.CreatedAt != nil {
		out.CreatedAt = i.CreatedAt.Unix()
	}
	if i.UpdatedAt != nil {
		out.UpdatedAt = i.UpdatedAt.Unix()
	}
	return out
}

// maxWorklogBulkEntries bounds one atomic period booking (one entry per day).
const maxWorklogBulkEntries = 366

type worklogBulkEntry struct {
	Date            string  `json:"date"`
	Duration        string  `json:"duration"`
	DurationMinutes int     `json:"duration_minutes"`
	StartTime       string  `json:"start_time"`
	EndTime         string  `json:"end_time"`
	Description     *string `json:"description"`
}

// worklogBulkRequest books several days on one project atomically.
type worklogBulkRequest struct {
	ProjectID   int                `json:"project_id"`
	ItemID      *int               `json:"item_id"`
	Description string             `json:"description"`
	Timezone    string             `json:"timezone"`
	Entries     []worklogBulkEntry `json:"entries"`
}

type worklogBulkResponse struct {
	Items []worklogDTO `json:"items"`
}

type worklogPatchRequest struct {
	ProjectID       Optional[int]    `json:"project_id"`
	ItemID          Optional[int]    `json:"item_id"`
	Description     Optional[string] `json:"description"`
	Date            Optional[string] `json:"date"`
	Duration        Optional[string] `json:"duration"`
	DurationMinutes Optional[int]    `json:"duration_minutes"`
	StartTime       Optional[string] `json:"start_time"`
	EndTime         Optional[string] `json:"end_time"`
	Timezone        Optional[string] `json:"timezone"`
	// Import (admin only) keeps updated_at from the source system and lifts the one-day cap; user_id cannot change.
	Import *worklogImportRequest `json:"import"`
}

type worklogDTO struct {
	ID                  int      `json:"id"`
	ProjectID           int      `json:"project_id"`
	CustomerID          int      `json:"customer_id"`
	UserID              *int     `json:"user_id"`
	ItemID              *int     `json:"item_id"`
	Description         string   `json:"description"`
	Date                int64    `json:"date"`
	StartTime           int64    `json:"start_time"`
	EndTime             int64    `json:"end_time"`
	DurationMinutes     int      `json:"duration_minutes"`
	CreatedAt           int64    `json:"created_at"`
	UpdatedAt           int64    `json:"updated_at"`
	CustomerName        string   `json:"customer_name"`
	CustomerBuiltinKey  string   `json:"customer_builtin_key,omitempty"`
	ProjectName         string   `json:"project_name"`
	UserName            string   `json:"user_name"`
	ItemTitle           string   `json:"item_title"`
	WorkspaceID         *int     `json:"workspace_id"`
	WorkspaceKey        string   `json:"workspace_key"`
	WorkspaceItemNumber int      `json:"workspace_item_number"`
	ProjectMaxHours     *float64 `json:"project_max_hours"`
	ProjectTotalHours   *float64 `json:"project_total_hours"`
	Warnings            []string `json:"warnings,omitempty"`
}

// aggregateWorklogs serves the report document: day-split minute groups and
// per-(user, project, customer) totals. A bounded civil-date range is
// required — unbounded aggregation would scan the whole table.
func aggregateWorklogs(deps Deps) Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		user, err := principal(r)
		if err != nil {
			return err
		}
		location, err := reportTimezone(r, user)
		if err != nil {
			return err
		}
		fromRaw, toRaw := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		if fromRaw == "" || toRaw == "" {
			return newError(http.StatusBadRequest, "invalid_request", "from and to (YYYY-MM-DD) are required")
		}
		// A report's date span is the bound on its work: cap the range so a
		// years-long request cannot monopolize the database (WI-1598).
		if err := enforceWorklogReportRange(fromRaw, toRaw, location); err != nil {
			return err
		}
		accessible, err := deps.TimeAccess.GetAccessibleProjects(user.ID)
		if err != nil {
			return internalError(err)
		}
		if accessible != nil && len(accessible) == 0 {
			return writeJSON(w, http.StatusOK, services.WorklogAggregate{
				Daily: []services.WorklogDailyAggregate{}, Totals: []services.WorklogTotalAggregate{},
			})
		}
		filter := repository.WorklogDetailFilter{AccessibleProjectIDs: accessible}
		if err := applyWorklogFilters(r, user, &filter); err != nil {
			return err
		}
		if err := scopeWorklogReader(deps, user.ID, &filter); err != nil {
			return err
		}
		result, err := deps.Worklogs.Aggregate(r.Context(), filter, location.String())
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return newError(http.StatusRequestTimeout, "request_canceled", "Report request was canceled")
			}
			return internalError(err)
		}
		return writeJSON(w, http.StatusOK, result)
	}
}

func listWorklogs(deps Deps) pageOperation[worklogDTO] {
	return func(r *http.Request) ([]worklogDTO, Pagination, int, error) {
		user, err := principal(r)
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		page, err := ParsePage(r)
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		accessible, err := deps.TimeAccess.GetAccessibleProjects(user.ID)
		if err != nil {
			return nil, Pagination{}, 0, internalError(err)
		}
		if accessible != nil && len(accessible) == 0 {
			return []worklogDTO{}, page, 0, nil
		}
		filter := repository.WorklogDetailFilter{AccessibleProjectIDs: accessible, Limit: page.PageSize, Offset: page.Offset}
		if err := applyWorklogFilters(r, user, &filter); err != nil {
			return nil, Pagination{}, 0, err
		}
		if err := scopeWorklogReader(deps, user.ID, &filter); err != nil {
			return nil, page, 0, err
		}
		worklogs, total, err := deps.Worklogs.ListPage(filter)
		if err != nil {
			return nil, Pagination{}, 0, internalError(err)
		}
		worklogs = redactWorklogs(r, deps, worklogs)
		return mapWorklogs(worklogs), page, total, nil
	}
}

func getWorklog(deps Deps) readOperation[worklogDTO] {
	return func(r *http.Request) (worklogDTO, error) {
		user, worklog, err := requireWorklog(r, deps)
		if err != nil {
			return worklogDTO{}, err
		}
		allowed, err := deps.TimeAccess.CanViewWorklog(user.ID, worklog.ID)
		if err != nil {
			return worklogDTO{}, internalError(err)
		}
		if !allowed {
			return worklogDTO{}, newError(http.StatusNotFound, "not_found", "Worklog was not found")
		}
		redacted := redactWorklogs(r, deps, []models.Worklog{*worklog})
		return worklogFromModel(&redacted[0], nil), nil
	}
}

func createWorklog(deps Deps) jsonOperation[worklogCreateRequest, worklogDTO] {
	return func(r *http.Request, input worklogCreateRequest) (worklogDTO, error) {
		user, err := principal(r)
		if err != nil {
			return worklogDTO{}, err
		}
		if input.Import != nil {
			if err := requireImportAdmin(deps.SystemAdmins, user.ID); err != nil {
				return worklogDTO{}, err
			}
			if input.ProjectID <= 0 {
				return worklogDTO{}, newError(http.StatusBadRequest, "invalid_request", "project_id is required")
			}
			if err := requireWorklogItem(r, deps, input.ItemID); err != nil {
				return worklogDTO{}, err
			}
			result, err := deps.Worklogs.CreateImported(input.Import.service(), worklogInput(input, user.Timezone))
			if err != nil {
				return worklogDTO{}, worklogError(err)
			}
			return worklogFromModel(result.Worklog, result.Warnings), nil
		}
		if err := requireWorklogBooking(deps, user.ID, input.ProjectID); err != nil {
			return worklogDTO{}, err
		}
		if err := requireWorklogItem(r, deps, input.ItemID); err != nil {
			return worklogDTO{}, err
		}
		result, err := deps.Worklogs.Create(user.ID, worklogInput(input, user.Timezone))
		if err != nil {
			return worklogDTO{}, worklogError(err)
		}
		return worklogFromModel(result.Worklog, result.Warnings), nil
	}
}

func createWorklogsBulk(deps Deps) jsonOperation[worklogBulkRequest, worklogBulkResponse] {
	return func(r *http.Request, input worklogBulkRequest) (worklogBulkResponse, error) {
		user, err := principal(r)
		if err != nil {
			return worklogBulkResponse{}, err
		}
		if len(input.Entries) == 0 || len(input.Entries) > maxWorklogBulkEntries {
			return worklogBulkResponse{}, newError(http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("entries must contain between 1 and %d items", maxWorklogBulkEntries))
		}
		if err := requireWorklogBooking(deps, user.ID, input.ProjectID); err != nil {
			return worklogBulkResponse{}, err
		}
		if err := requireWorklogItem(r, deps, input.ItemID); err != nil {
			return worklogBulkResponse{}, err
		}
		inputs := make([]services.WorklogMutationInput, len(input.Entries))
		for i, e := range input.Entries {
			description := input.Description
			if e.Description != nil {
				description = *e.Description
			}
			inputs[i] = worklogInput(worklogCreateRequest{
				ProjectID: input.ProjectID, ItemID: input.ItemID, Description: description,
				Date: e.Date, Duration: e.Duration, DurationMinutes: e.DurationMinutes,
				StartTime: e.StartTime, EndTime: e.EndTime, Timezone: input.Timezone,
			}, user.Timezone)
		}
		results, err := deps.Worklogs.CreateBatch(user.ID, inputs)
		if err != nil {
			return worklogBulkResponse{}, worklogError(err)
		}
		out := worklogBulkResponse{Items: make([]worklogDTO, len(results))}
		for i, res := range results {
			out.Items[i] = worklogFromModel(res.Worklog, res.Warnings)
		}
		return out, nil
	}
}

func updateWorklog(deps Deps) jsonOperation[worklogPatchRequest, worklogDTO] {
	return func(r *http.Request, patch worklogPatchRequest) (worklogDTO, error) {
		if worklogPatchHasInvalidNull(patch) {
			return worklogDTO{}, newError(http.StatusBadRequest, "invalid_request", "Only item_id may be null")
		}
		if patch.Import != nil { // the admin gate first: a non-admin must not learn which worklog ids exist
			caller, err := principal(r)
			if err != nil {
				return worklogDTO{}, err
			}
			if err := requireImportAdmin(deps.SystemAdmins, caller.ID); err != nil {
				return worklogDTO{}, err
			}
		}
		user, current, err := requireWorklog(r, deps)
		if err != nil {
			return worklogDTO{}, err
		}
		if patch.Import != nil {
			if patch.Import.UserID != nil || patch.Import.CreatedAt != nil {
				return worklogDTO{}, newError(http.StatusBadRequest, "invalid_request", "import.user_id and import.created_at cannot be changed on update")
			}
			input := mergeWorklogPatch(current, patch, user.Timezone)
			if err := requireWorklogItem(r, deps, input.ItemID); err != nil {
				return worklogDTO{}, err
			}
			var updatedAt int64
			if patch.Import.UpdatedAt != nil {
				updatedAt = patch.Import.UpdatedAt.Unix()
			}
			result, err := deps.Worklogs.UpdateImported(current.ID, updatedAt, input)
			if err != nil {
				return worklogDTO{}, worklogError(err)
			}
			return worklogFromModel(result.Worklog, result.Warnings), nil
		}
		allowed, err := deps.TimeAccess.CanEditWorklog(user.ID, current.ID)
		if err != nil {
			return worklogDTO{}, internalError(err)
		}
		if !allowed {
			return worklogDTO{}, newError(http.StatusNotFound, "not_found", "Worklog was not found")
		}
		input := mergeWorklogPatch(current, patch, user.Timezone)
		if err := requireWorklogBooking(deps, user.ID, input.ProjectID); err != nil {
			return worklogDTO{}, err
		}
		if err := requireWorklogItem(r, deps, input.ItemID); err != nil {
			return worklogDTO{}, err
		}
		result, err := deps.Worklogs.Update(user.ID, current.ID, input)
		if err != nil {
			return worklogDTO{}, worklogError(err)
		}
		return worklogFromModel(result.Worklog, result.Warnings), nil
	}
}

func deleteWorklog(deps Deps) commandOperation {
	return func(r *http.Request) error {
		user, worklog, err := requireWorklog(r, deps)
		if err != nil {
			return err
		}
		allowed, err := deps.TimeAccess.CanEditWorklog(user.ID, worklog.ID)
		if err != nil {
			return internalError(err)
		}
		if !allowed {
			return newError(http.StatusNotFound, "not_found", "Worklog was not found")
		}
		return worklogError(deps.Worklogs.Delete(worklog.ID))
	}
}

func listItemWorklogs(deps Deps) pageOperation[worklogDTO] {
	return func(r *http.Request) ([]worklogDTO, Pagination, int, error) {
		item, err := requireItem(r, deps, deps.Access.CanViewWorkspace)
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		page, err := ParsePage(r)
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		user, err := principal(r)
		if err != nil {
			return nil, page, 0, err
		}
		projectIDs, err := deps.TimeAccess.GetAccessibleProjects(user.ID)
		if err != nil {
			return nil, page, 0, internalError(err)
		}
		filter := repository.WorklogDetailFilter{ItemID: &item.ID, AccessibleProjectIDs: projectIDs, Limit: page.PageSize, Offset: page.Offset}
		if err := scopeWorklogReader(deps, user.ID, &filter); err != nil {
			return nil, page, 0, err
		}
		worklogs, total, err := deps.Worklogs.ListPage(filter)
		if err != nil {
			return nil, page, 0, internalError(err)
		}
		return mapWorklogs(worklogs), page, total, nil
	}
}

func listProjectWorklogs(deps Deps) pageOperation[worklogDTO] {
	return func(r *http.Request) ([]worklogDTO, Pagination, int, error) {
		user, err := principal(r)
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		projectID, err := pathID(r, "project_id")
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		allowed, err := deps.TimeAccess.CanViewProject(user.ID, projectID)
		if err != nil {
			return nil, Pagination{}, 0, internalError(err)
		}
		if !allowed {
			return nil, Pagination{}, 0, newError(http.StatusNotFound, "not_found", "Time project was not found")
		}
		page, err := ParsePage(r)
		if err != nil {
			return nil, Pagination{}, 0, err
		}
		filter := repository.WorklogDetailFilter{ProjectID: &projectID, Limit: page.PageSize, Offset: page.Offset}
		if err := applyWorklogDetailDates(r, user, &filter); err != nil {
			return nil, Pagination{}, 0, err
		}
		if err := scopeWorklogReader(deps, user.ID, &filter); err != nil {
			return nil, page, 0, err
		}
		worklogs, total, err := deps.Worklogs.ListPage(filter)
		if err != nil {
			return nil, Pagination{}, 0, internalError(err)
		}
		worklogs = redactWorklogs(r, deps, worklogs)
		return mapWorklogs(worklogs), page, total, nil
	}
}

// scopeWorklogReader applies ownership filtering before pagination and totals.
func scopeWorklogReader(deps Deps, userID int, filter *repository.WorklogDetailFilter) error {
	managed, err := deps.TimeAccess.GetManagedProjects(userID)
	if err != nil {
		return internalError(err)
	}
	if managed != nil {
		filter.ViewerID = &userID
		filter.ManagedProjectIDs = managed
	}
	return nil
}

func requireWorklog(r *http.Request, deps Deps) (*models.User, *models.Worklog, error) {
	user, err := principal(r)
	if err != nil {
		return nil, nil, err
	}
	id, err := pathID(r, "worklog_id")
	if err != nil {
		return nil, nil, err
	}
	worklog, err := deps.Worklogs.Get(id)
	if err != nil {
		return nil, nil, worklogError(err)
	}
	return user, worklog, nil
}

func requireWorklogBooking(deps Deps, userID, projectID int) error {
	if projectID <= 0 {
		return newError(http.StatusBadRequest, "invalid_request", "project_id is required")
	}
	allowed, err := deps.TimeAccess.CanBookTimeOnProject(userID, projectID)
	if err != nil {
		return internalError(err)
	}
	if !allowed {
		return newError(http.StatusNotFound, "not_found", "Time project was not found")
	}
	return nil
}

func requireWorklogItem(r *http.Request, deps Deps, itemID *int) error {
	if itemID == nil {
		return nil
	}
	if *itemID <= 0 {
		return newError(http.StatusBadRequest, "invalid_request", "item_id is invalid")
	}
	_, err := requireItemID(r, deps, *itemID, deps.Access.CanViewWorkspace)
	return err
}

func applyWorklogFilters(r *http.Request, user *models.User, filter *repository.WorklogDetailFilter) error {
	if err := applyWorklogDateRange(r, user, &filter.DateFromUnix, &filter.DateToExclusiveUnix); err != nil {
		return err
	}
	if raw := r.URL.Query().Get("project_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return newError(http.StatusBadRequest, "invalid_request", "project_id is invalid")
		}
		filter.ProjectID = &id
	}
	if raw := r.URL.Query().Get("user_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return newError(http.StatusBadRequest, "invalid_request", "user_id is invalid")
		}
		filter.UserID = &id
	}
	if raw := r.URL.Query().Get("customer_id"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return newError(http.StatusBadRequest, "invalid_request", "customer_id is invalid")
		}
		filter.CustomerID = &id
	}
	return nil
}

func applyWorklogDetailDates(r *http.Request, user *models.User, filter *repository.WorklogDetailFilter) error {
	return applyWorklogDateRange(r, user, &filter.DateFromUnix, &filter.DateToExclusiveUnix)
}

// reportTimezone resolves the optional timezone query parameter used to
// interpret civil date filters, falling back to the acting user's profile
// timezone so client-side grouping and server-side inclusion agree.
func reportTimezone(r *http.Request, user *models.User) (*time.Location, error) {
	raw := r.URL.Query().Get("timezone")
	if raw == "" {
		raw = user.Timezone
	}
	_, location, err := services.ResolveTimezone(raw)
	if err != nil {
		return nil, newError(http.StatusBadRequest, "invalid_request", err.Error())
	}
	return location, nil
}

// maxWorklogReportRangeDays bounds one report request. A year of daily
// granularity covers every legitimate report; longer spans are the
// resource-exhaustion shape the bound exists for (WI-1598).
const maxWorklogReportRangeDays = 366

// enforceWorklogReportRange rejects report requests whose inclusive date
// span exceeds the maximum range.
func enforceWorklogReportRange(fromRaw, toRaw string, location *time.Location) error {
	start, _, err := services.CivilDateRangeUTC(fromRaw, fromRaw, location)
	if err != nil {
		return newError(http.StatusBadRequest, "invalid_request", "from must use YYYY-MM-DD")
	}
	_, end, err := services.CivilDateRangeUTC(toRaw, toRaw, location)
	if err != nil {
		return newError(http.StatusBadRequest, "invalid_request", "to must use YYYY-MM-DD")
	}
	days := (end.Unix() - start.Unix()) / (24 * 60 * 60)
	if days > maxWorklogReportRangeDays {
		return newError(http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("report range exceeds %d days; split the request into smaller ranges", maxWorklogReportRangeDays))
	}
	return nil
}

func applyWorklogDateRange(r *http.Request, user *models.User, from, to **int64) error {
	if raw := r.URL.Query().Get("from"); raw != "" {
		location, err := reportTimezone(r, user)
		if err != nil {
			return err
		}
		start, _, err := services.CivilDateRangeUTC(raw, raw, location)
		if err != nil {
			return newError(http.StatusBadRequest, "invalid_request", "from must use YYYY-MM-DD")
		}
		value := start.Unix()
		*from = &value
	}
	if raw := r.URL.Query().Get("to"); raw != "" {
		location, err := reportTimezone(r, user)
		if err != nil {
			return err
		}
		_, end, err := services.CivilDateRangeUTC(raw, raw, location)
		if err != nil {
			return newError(http.StatusBadRequest, "invalid_request", "to must use YYYY-MM-DD")
		}
		value := end.Unix()
		*to = &value
	}
	return nil
}

func worklogInput(input worklogCreateRequest, userTimezone string) services.WorklogMutationInput {
	return services.WorklogMutationInput{
		ProjectID: input.ProjectID, ItemID: input.ItemID, Description: input.Description,
		Date: input.Date, Duration: input.Duration, DurationMinutes: input.DurationMinutes,
		StartTime: input.StartTime, EndTime: input.EndTime, Timezone: input.Timezone,
		UserTimezone: userTimezone,
	}
}

func mergeWorklogPatch(current *models.Worklog, patch worklogPatchRequest, userTimezone string) services.WorklogMutationInput {
	input := services.WorklogMutationInput{
		ProjectID: current.ProjectID, ItemID: current.ItemID, Description: current.Description,
		Date:            time.Unix(current.Date, 0).UTC().Format("2006-01-02"),
		DurationMinutes: current.DurationMins, UserTimezone: userTimezone,
		StoredStartUnix: current.StartTime, StoredEndUnix: current.EndTime,
	}
	if patch.ProjectID.Set {
		input.ProjectID = patch.ProjectID.Value
	}
	if patch.ItemID.Set {
		input.ItemID = optionalNullableValue(patch.ItemID)
	}
	if patch.Description.Set {
		input.Description = patch.Description.Value
	}
	if patch.Date.Set {
		input.Date = patch.Date.Value
	}
	if patch.Timezone.Set {
		input.Timezone = patch.Timezone.Value
	}
	if patch.StartTime.Set {
		input.StartTime = patch.StartTime.Value
	}
	if patch.EndTime.Set {
		input.EndTime = patch.EndTime.Value
	}
	switch {
	case patch.Duration.Set || patch.DurationMinutes.Set:
		// Duration-only input restarts from local midnight on the entry date.
		// Supplied clocks keep precedence and are cross-checked in the service.
		if !patch.StartTime.Set && !patch.EndTime.Set {
			input.StoredStartUnix = 0
			input.StoredEndUnix = 0
		}
		input.DurationMinutes = 0
		if patch.Duration.Set {
			input.Duration = patch.Duration.Value
		} else {
			input.DurationMinutes = patch.DurationMinutes.Value
		}
	case patch.Date.Set || patch.StartTime.Set || patch.EndTime.Set:
		// Date or clock edits reconstruct the interval from the patched or
		// stored civil clocks resolved on the selected day.
		input.DurationMinutes = 0
	default:
		input.PreserveStored = true
	}
	return input
}

func worklogPatchHasInvalidNull(patch worklogPatchRequest) bool {
	return patch.ProjectID.Null || patch.Description.Null || patch.Date.Null || patch.Duration.Null ||
		patch.DurationMinutes.Null || patch.StartTime.Null || patch.EndTime.Null || patch.Timezone.Null
}

func redactWorklogs(r *http.Request, deps Deps, worklogs []models.Worklog) []models.Worklog {
	user, _ := principal(r)
	return services.RedactInaccessibleWorklogItems(worklogs, func(workspaceID int) (bool, error) {
		return deps.Access.CanViewWorkspace(user.ID, workspaceID)
	})
}

func mapWorklogs(worklogs []models.Worklog) []worklogDTO {
	result := make([]worklogDTO, len(worklogs))
	for i := range worklogs {
		result[i] = worklogFromModel(&worklogs[i], nil)
	}
	return result
}

func worklogFromModel(worklog *models.Worklog, warnings []string) worklogDTO {
	return worklogDTO{
		ID: worklog.ID, ProjectID: worklog.ProjectID, CustomerID: worklog.CustomerID,
		UserID: worklog.UserID, ItemID: worklog.ItemID, Description: worklog.Description,
		Date: worklog.Date, StartTime: worklog.StartTime, EndTime: worklog.EndTime,
		DurationMinutes: worklog.DurationMins, CreatedAt: worklog.CreatedAt, UpdatedAt: worklog.UpdatedAt,
		CustomerName: worklog.CustomerName, CustomerBuiltinKey: worklog.CustomerBuiltinKey,
		ProjectName: worklog.ProjectName, UserName: worklog.UserName,
		ItemTitle: worklog.ItemTitle, WorkspaceID: worklog.WorkspaceID, WorkspaceKey: worklog.WorkspaceKey,
		WorkspaceItemNumber: worklog.WorkspaceItemNumber, ProjectMaxHours: worklog.ProjectMaxHours,
		ProjectTotalHours: worklog.ProjectTotalHours, Warnings: warnings,
	}
}

func worklogError(err error) error {
	if err == nil {
		return nil
	}
	var batchErr *services.WorklogBatchError
	if errors.As(err, &batchErr) {
		inner := worklogError(batchErr.Err)
		var apiErr *Error
		if errors.As(inner, &apiErr) && apiErr.Status < http.StatusInternalServerError {
			return newError(apiErr.Status, apiErr.Code, fmt.Sprintf("entries[%d]: %s", batchErr.Index, apiErr.Message))
		}
		return inner
	}
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return newError(http.StatusNotFound, "not_found", "Worklog was not found")
	case errors.Is(err, services.ErrWorklogProjectNotFound):
		return newError(http.StatusNotFound, "not_found", "Time project was not found")
	case errors.Is(err, services.ErrWorklogProjectInactive),
		errors.Is(err, services.ErrWorklogCustomerMissing),
		errors.Is(err, services.ErrWorklogImportUserNotFound),
		errors.Is(err, services.ErrWorklogInvalidInput):
		return newError(http.StatusBadRequest, "invalid_request", err.Error())
	default:
		return internalError(err)
	}
}

// listHolidays returns the public holidays that time tracking should treat as
// non-working days. Any authenticated caller may read them; a missing calendar
// yields calendar_found=false rather than an error.
func listHolidays(deps Deps) readOperation[services.HolidayResult] {
	return func(r *http.Request) (services.HolidayResult, error) {
		if _, err := principal(r); err != nil {
			return services.HolidayResult{}, err
		}
		fromRaw, toRaw := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		if fromRaw == "" || toRaw == "" {
			return services.HolidayResult{}, newError(http.StatusBadRequest, "invalid_request", "from and to (YYYY-MM-DD) are required")
		}
		from, err := time.Parse(time.DateOnly, fromRaw)
		if err != nil {
			return services.HolidayResult{}, newError(http.StatusBadRequest, "invalid_request", "from must use YYYY-MM-DD")
		}
		to, err := time.Parse(time.DateOnly, toRaw)
		if err != nil {
			return services.HolidayResult{}, newError(http.StatusBadRequest, "invalid_request", "to must use YYYY-MM-DD")
		}
		if to.Before(from) {
			return services.HolidayResult{}, newError(http.StatusBadRequest, "invalid_request", "to must not be before from")
		}
		if int(to.Sub(from).Hours()/24) > maxWorklogReportRangeDays {
			return services.HolidayResult{}, newError(http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("range exceeds %d days; split the request into smaller ranges", maxWorklogReportRangeDays))
		}
		if deps.Holidays == nil {
			return services.HolidayResult{Holidays: []services.PublicHoliday{}}, nil
		}
		result, err := deps.Holidays.Between(r.Context(), from, to)
		if err != nil {
			return services.HolidayResult{}, internalError(err)
		}
		return *result, nil
	}
}
