// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/content"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

// maxPageFilterSearch is the longest search text of a values request.
const maxPageFilterSearch = 200

// pageFilterChoice is one choice of a page filter control.
type pageFilterChoice struct {
	Value json.RawMessage
	Label string
}

// ListDocumentPageFilterValues implements gen.StrictServerInterface. The
// filter and its values query come from the saved document; the request only
// names the report and the filter, and may search. The query runs through
// storedQueryRequest and the query engine as the caller, exactly like
// runDocumentQuery, so the caller's data source access, data policies,
// read-only enforcement and limits apply (ADR-0007, ADR-0029).
func (s *Server) ListDocumentPageFilterValues(ctx context.Context, req gen.ListDocumentPageFilterValuesRequestObject) (gen.ListDocumentPageFilterValuesResponseObject, error) {
	svc, err := s.content()
	if err != nil {
		return nil, err
	}
	// GetItem needs view access to the document.
	item, err := svc.GetItem(ctx, content.KindDocument, req.DocumentId)
	if err != nil {
		return nil, contentError(err)
	}
	if req.Body == nil || req.Body.ReportId == "" {
		return nil, clientError(http.StatusBadRequest, "A reportId is required.")
	}
	search := deref(req.Body.Search)
	if len(search) > maxPageFilterSearch {
		return nil, clientError(http.StatusBadRequest, "The search text is too long.")
	}
	if _, ok := content.DocumentPageFilters(item.Definition, req.Body.ReportId); !ok {
		return nil, clientError(http.StatusNotFound, "The document has no such report.")
	}
	filter, ok := content.FindDocumentPageFilter(item.Definition, req.Body.ReportId, req.FilterId)
	if !ok {
		return nil, clientError(http.StatusNotFound, "The report has no such page filter.")
	}
	if filter.ValuesQueryID == "" || (filter.Control != "dropdown" && filter.Control != "multiselect") {
		return nil, clientError(http.StatusNotFound, "The page filter has no values query.")
	}
	stored := findStoredQuery(item.Definition, filter.ValuesQueryID)
	if stored == nil {
		return nil, clientError(http.StatusUnprocessableEntity, "The page filter's values query is not in the document.")
	}
	if s.deps.Queries == nil {
		return nil, errNoQueries
	}
	// No prompt answers, no page filters and no drill: the stored query alone.
	r, err := s.storedQueryRequest(ctx, item, *stored, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	r.MaxRows = content.MaxPageFilterChoices + 1
	x, err := s.deps.Queries.Run(ctx, s.principal(ctx), r)
	if err != nil {
		return nil, queryError(err)
	}
	tbl, err := schedule.CollectTable(ctx, x)
	if err != nil {
		return nil, queryError(err)
	}
	choices, truncated, err := pageFilterChoices(tbl, search)
	if err != nil {
		return nil, err
	}
	out := gen.ListDocumentPageFilterValues200JSONResponse{Truncated: truncated}
	out.Values = make([]struct {
		Label string            `json:"label"`
		Value gen.SemanticValue `json:"value"`
	}, len(choices))
	for i, c := range choices {
		out.Values[i].Label = c.Label
		out.Values[i].Value = c.Value
	}
	return out, nil
}

// pageFilterChoices reads the choices out of the result of a values query:
// the first column is the value, the optional second its label. Nulls are
// skipped and repeated values kept once. At most content.MaxPageFilterChoices
// are kept (truncated is set when there were more). search is a
// case-insensitive substring of the label or value, matched here and never
// by the database.
func pageFilterChoices(t *schedule.Table, search string) (choices []pageFilterChoice, truncated bool, err error) {
	if len(t.Columns) == 0 || len(t.Data) == 0 {
		return nil, t.Truncated, nil
	}
	needle := strings.ToLower(search)
	seen := map[string]bool{}
	choices = []pageFilterChoice{}
	for i := range t.Data[0] {
		raw, text, ok := choiceValue(t.Columns[0].Type, t.Data[0][i])
		if !ok || seen[string(raw)] {
			continue
		}
		seen[string(raw)] = true
		if len(choices) >= content.MaxPageFilterChoices {
			truncated = true
			break
		}
		label := text
		if len(t.Data) > 1 && i < len(t.Data[1]) {
			if _, l, ok := choiceValue(t.Columns[1].Type, t.Data[1][i]); ok {
				label = l
			}
		}
		if needle != "" && !strings.Contains(strings.ToLower(label), needle) && !strings.Contains(strings.ToLower(text), needle) {
			continue
		}
		choices = append(choices, pageFilterChoice{Value: raw, Label: label})
	}
	return choices, truncated || t.Truncated, nil
}

// choiceValue turns a result cell into a filter value (a JSON string, number
// or boolean) and its text. ok is false for null and for a value that is no
// scalar.
func choiceValue(typ string, v any) (raw json.RawMessage, text string, ok bool) {
	str := func(s string) (json.RawMessage, string, bool) {
		b, err := json.Marshal(s)
		return b, s, err == nil
	}
	num := func(s string) (json.RawMessage, string, bool) {
		return json.RawMessage(s), s, true
	}
	switch x := v.(type) {
	case nil:
		return nil, "", false
	case time.Time:
		if typ == "date" {
			return str(x.Format("2006-01-02"))
		}
		return str(x.UTC().Format(time.RFC3339))
	case string:
		// Decimals arrive as text; a numeric column stays a number.
		if typ == "integer" || typ == "decimal" || typ == "float" {
			if _, err := strconv.ParseFloat(x, 64); err == nil && json.Valid([]byte(x)) {
				return num(x)
			}
		}
		return str(x)
	case bool:
		return json.RawMessage(strconv.FormatBool(x)), strconv.FormatBool(x), true
	case int:
		return num(strconv.FormatInt(int64(x), 10))
	case int8:
		return num(strconv.FormatInt(int64(x), 10))
	case int16:
		return num(strconv.FormatInt(int64(x), 10))
	case int32:
		return num(strconv.FormatInt(int64(x), 10))
	case int64:
		return num(strconv.FormatInt(x, 10))
	case uint8:
		return num(strconv.FormatUint(uint64(x), 10))
	case uint16:
		return num(strconv.FormatUint(uint64(x), 10))
	case uint32:
		return num(strconv.FormatUint(uint64(x), 10))
	case uint64:
		return num(strconv.FormatUint(x, 10))
	case float32:
		return num(strconv.FormatFloat(float64(x), 'g', -1, 32))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, "", false
		}
		return num(strconv.FormatFloat(x, 'g', -1, 64))
	case fmt.Stringer:
		return str(x.String())
	}
	return nil, "", false
}
