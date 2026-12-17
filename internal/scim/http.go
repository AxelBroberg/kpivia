// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AxelBroberg/kpivia/internal/audit"
	"github.com/AxelBroberg/kpivia/internal/platform/logging"
)

// ContentType is the media type of SCIM responses (RFC 7644 section 3.1).
// maxStartIndex bounds startIndex so paging offsets always fit the database's
// 32-bit integers.
const maxStartIndex = 1_000_000

// ContentType is the SCIM media type.
const ContentType = "application/scim+json"

// Schema URNs.
const (
	schemaUser     = "urn:ietf:params:scim:schemas:core:2.0:User"
	schemaGroup    = "urn:ietf:params:scim:schemas:core:2.0:Group"
	schemaList     = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	schemaError    = "urn:ietf:params:scim:api:messages:2.0:Error"
	schemaSPConfig = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	schemaResType  = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
)

const (
	maxBody      = 1 << 20
	defaultCount = 100
	maxCount     = 200
)

// Handler serves /scim/v2.
type Handler struct {
	svc      *Service
	mux      *http.ServeMux
	patterns []string
	throttle *failureThrottle
}

// NewHandler returns the SCIM HTTP handler. Mount it at "/scim/v2/".
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, mux: http.NewServeMux(), throttle: newFailureThrottle()}
	route := func(pattern string, fn func(http.ResponseWriter, *http.Request, *session)) {
		h.patterns = append(h.patterns, pattern)
		h.mux.HandleFunc(pattern, h.authenticated(fn))
	}
	route("GET /scim/v2/ServiceProviderConfig", h.serviceProviderConfig)
	route("GET /scim/v2/ResourceTypes", h.resourceTypes)
	route("GET /scim/v2/ResourceTypes/{id}", h.resourceType)
	route("GET /scim/v2/Schemas", h.schemas)
	route("GET /scim/v2/Schemas/{id}", h.schema)

	route("GET /scim/v2/Users", h.listUsers)
	route("POST /scim/v2/Users", h.createUser)
	route("GET /scim/v2/Users/{id}", h.getUser)
	route("PUT /scim/v2/Users/{id}", h.putUser)
	route("PATCH /scim/v2/Users/{id}", h.patchUser)
	route("DELETE /scim/v2/Users/{id}", h.deleteUser)

	route("GET /scim/v2/Groups", h.listGroups)
	route("POST /scim/v2/Groups", h.createGroup)
	route("GET /scim/v2/Groups/{id}", h.getGroup)
	route("PUT /scim/v2/Groups/{id}", h.putGroup)
	route("PATCH /scim/v2/Groups/{id}", h.patchGroup)
	route("DELETE /scim/v2/Groups/{id}", h.deleteGroup)

	// Everything else, including unsupported methods and operations such as
	// /Bulk, /Me and /.search: a SCIM error after authentication.
	h.mux.HandleFunc("/scim/v2/", h.authenticated(func(w http.ResponseWriter, r *http.Request, _ *session) {
		writeError(w, r, &Error{Status: http.StatusNotFound, Detail: "No SCIM endpoint matches this request."})
	}))
	return h
}

// Patterns lists the ServeMux patterns of every operation ("GET
// /scim/v2/Users/{id}"). Every one of them requires the SCIM token; the
// authorisation tests walk this list so that a new operation cannot be added
// without being covered.
func (h *Handler) Patterns() []string { return append([]string(nil), h.patterns...) }

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.mux.ServeHTTP(w, r) }

// authenticated requires a valid SCIM bearer token. Browser sessions and API
// tokens do not work here, and the SCIM token works nowhere else.
func (h *Handler) authenticated(fn func(http.ResponseWriter, *http.Request, *session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		secret, ok := bearer(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="scim"`)
			writeError(w, r, &Error{Status: http.StatusUnauthorized, Detail: "A SCIM bearer token is required."})
			return
		}
		ip := audit.ClientFromContext(ctx).IP
		if blocked, wait := h.throttle.blocked(ip); blocked {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeError(w, r, &Error{Status: http.StatusTooManyRequests, Detail: "Too many failed authentication attempts. Try again later."})
			return
		}
		sess, err := h.svc.authenticate(ctx, secret)
		switch {
		case errors.Is(err, ErrUnauthenticated):
			if h.throttle.fail(ip) {
				h.svc.auditThrottled(ctx)
			}
			w.Header().Set("WWW-Authenticate", `Bearer realm="scim", error="invalid_token"`)
			writeError(w, r, &Error{Status: http.StatusUnauthorized, Detail: "The SCIM token is invalid or has been revoked."})
			return
		case errors.Is(err, ErrTokenExpired):
			w.Header().Set("WWW-Authenticate", `Bearer realm="scim", error="invalid_token"`)
			writeError(w, r, &Error{Status: http.StatusUnauthorized, Detail: "The SCIM token has expired. Create a new one in Kpivia."})
			return
		case errors.Is(err, ErrDisabled):
			writeError(w, r, &Error{Status: http.StatusForbidden, Detail: "SCIM provisioning is disabled."})
			return
		case err != nil:
			writeError(w, r, err)
			return
		}
		h.throttle.succeed(ip)
		ctx = audit.WithActor(ctx, sess.actor)
		ctx = logging.NewContext(ctx, logging.FromContext(ctx).With("scim_token_id", sess.actor.ID))
		fn(w, r.WithContext(ctx), sess)
	}
}

func bearer(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || len(token) > 256 {
		return "", false
	}
	return token, true
}

// scimError is the wire form of an error (RFC 7644 section 3.12).
type scimError struct {
	Schemas  []string `json:"schemas"`
	Status   string   `json:"status"`
	ScimType string   `json:"scimType,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	var pe *patchError
	switch {
	case errors.As(err, &e):
	case errors.As(err, &pe):
		e = &Error{Status: http.StatusBadRequest, ScimType: pe.scimType, Detail: pe.detail}
		if pe.scimType == "tooMany" {
			e.Status = http.StatusRequestEntityTooLarge
		}
	default:
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			e = &Error{Status: http.StatusRequestEntityTooLarge, Detail: "The request body is too large."}
			break
		}
		logging.FromContext(r.Context()).ErrorContext(r.Context(), "scim request failed", slog.Any("error", err))
		e = &Error{Status: http.StatusInternalServerError, Detail: "The server could not complete the request."}
	}
	body := scimError{Schemas: []string{schemaError}, Status: strconv.Itoa(e.Status), ScimType: e.ScimType, Detail: e.Detail}
	writeJSON(w, e.Status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	h.Set("Content-Type", ContentType)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the status is sent; an encoding error cannot be reported
}

// readBody decodes the JSON object of a request with lower-cased keys.
func readBody(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || (mt != "application/json" && mt != ContentType) {
		return nil, &Error{Status: http.StatusUnsupportedMediaType, Detail: "Send the body as application/scim+json."}
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, &Error{Status: http.StatusBadRequest, ScimType: "invalidSyntax", Detail: "The request body is not valid JSON."}
	}
	m, ok := lowerKeys(v).(map[string]any)
	if !ok {
		return nil, &Error{Status: http.StatusBadRequest, ScimType: "invalidSyntax", Detail: "The request body must be a JSON object."}
	}
	return m, nil
}

func (h *Handler) base(r *http.Request) string {
	if b := h.svc.BaseURL(); b != "" {
		return b
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/scim/v2"
}

func etagOf(t time.Time) string { return fmt.Sprintf(`W/"%d"`, t.UnixMicro()) }

// checkIfMatch implements optimistic concurrency: a request that names
// versions must name the current one (RFC 7644 section 3.14).
func checkIfMatch(r *http.Request, modified time.Time) error {
	h := strings.TrimSpace(r.Header.Get("If-Match"))
	if h == "" || h == "*" {
		return nil
	}
	cur := strings.TrimPrefix(etagOf(modified), "W/")
	for _, e := range strings.Split(h, ",") {
		if strings.TrimPrefix(strings.TrimSpace(e), "W/") == cur {
			return nil
		}
	}
	return &Error{Status: http.StatusPreconditionFailed, Detail: "The resource changed since you read it."}
}

func pathID(r *http.Request, what string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.Nil, errNotFound(what)
	}
	return id, nil
}

// listParams reads filter, startIndex and count.
func listParams(r *http.Request) (ListQuery, error) {
	q := r.URL.Query()
	lq := ListQuery{Start: 1, Count: defaultCount}
	if s := q.Get("startIndex"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 1 {
			lq.Start = min(n, maxStartIndex)
		}
	}
	if s := q.Get("count"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			lq.Count = max(0, min(n, maxCount))
		}
	}
	if s := strings.TrimSpace(q.Get("filter")); s != "" {
		f, err := ParseFilter(s)
		if err != nil {
			return lq, &Error{Status: http.StatusBadRequest, ScimType: "invalidFilter", Detail: "The filter is not valid: " + strings.TrimPrefix(err.Error(), "invalid filter: ")}
		}
		lq.Filter = f
	}
	return lq, nil
}

func writeList(w http.ResponseWriter, lq ListQuery, total int, resources []map[string]any) {
	if resources == nil {
		resources = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schemas": []string{schemaList}, "totalResults": total, "startIndex": lq.Start,
		"itemsPerPage": len(resources), "Resources": resources,
	})
}

func (h *Handler) userJSON(r *http.Request, u User) map[string]any {
	m := map[string]any{
		"schemas": []string{schemaUser}, "id": u.ID.String(), "userName": u.UserName, "displayName": u.DisplayName,
		"name":   map[string]any{"formatted": u.DisplayName},
		"emails": []map[string]any{{"value": u.UserName, "type": "work", "primary": true}},
		"active": u.Active,
		"meta": map[string]any{
			"resourceType": "User", "created": u.Created.UTC().Format(time.RFC3339), "lastModified": u.Modified.UTC().Format(time.RFC3339),
			"location": h.base(r) + "/Users/" + u.ID.String(), "version": etagOf(u.Modified),
		},
	}
	if u.ExternalID != "" {
		m["externalId"] = u.ExternalID
	}
	groups := make([]map[string]any, len(u.Groups))
	for i, g := range u.Groups {
		groups[i] = map[string]any{"value": g.ID.String(), "display": g.Name, "type": "direct", "$ref": h.base(r) + "/Groups/" + g.ID.String()}
	}
	m["groups"] = groups
	return m
}

func (h *Handler) groupJSON(r *http.Request, g Group, withMembers bool) map[string]any {
	m := map[string]any{
		"schemas": []string{schemaGroup}, "id": g.ID.String(), "displayName": g.DisplayName,
		"meta": map[string]any{
			"resourceType": "Group", "created": g.Created.UTC().Format(time.RFC3339), "lastModified": g.Modified.UTC().Format(time.RFC3339),
			"location": h.base(r) + "/Groups/" + g.ID.String(), "version": etagOf(g.Modified),
		},
	}
	if g.ExternalID != "" {
		m["externalId"] = g.ExternalID
	}
	if withMembers {
		ms := make([]map[string]any, len(g.Members))
		for i, mem := range g.Members {
			ms[i] = map[string]any{"value": mem.ID.String(), "display": mem.Display, "type": "User", "$ref": h.base(r) + "/Users/" + mem.ID.String()}
		}
		m["members"] = ms
	}
	return m
}

func excludesMembers(r *http.Request) bool {
	for _, a := range strings.Split(r.URL.Query().Get("excludedAttributes"), ",") {
		if strings.EqualFold(strings.TrimSpace(a), "members") {
			return true
		}
	}
	return false
}

// userChangeFromBody reads a user resource (POST and PUT bodies).
func userChangeFromBody(body map[string]any) (userChange, error) {
	var c userChange
	for k, v := range body {
		switch k {
		case "schemas", "id", "meta", "groups":
			continue // read-only or not an attribute
		}
		if err := c.applyPath("replace", k, v); err != nil {
			return c, err
		}
	}
	return c, nil
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request, _ *session) {
	lq, err := listParams(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	users, total, err := h.svc.ListUsers(r.Context(), lq)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]map[string]any, len(users))
	for i, u := range users {
		res[i] = h.userJSON(r, u)
	}
	writeList(w, lq, total, res)
}

func (h *Handler) getUser(w http.ResponseWriter, r *http.Request, _ *session) {
	id, err := pathID(r, "User")
	if err != nil {
		writeError(w, r, err)
		return
	}
	u, err := h.svc.GetUser(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.respondUser(w, r, http.StatusOK, u)
}

func (h *Handler) respondUser(w http.ResponseWriter, r *http.Request, status int, u User) {
	w.Header().Set("ETag", etagOf(u.Modified))
	if status == http.StatusCreated {
		w.Header().Set("Location", h.base(r)+"/Users/"+u.ID.String())
	}
	writeJSON(w, status, h.userJSON(r, u))
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request, _ *session) {
	body, err := readBody(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	c, err := userChangeFromBody(body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	u, err := h.svc.CreateUser(r.Context(), c)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.respondUser(w, r, http.StatusCreated, u)
}

// changeUser runs a change after checking the If-Match precondition.
func (h *Handler) changeUser(w http.ResponseWriter, r *http.Request, build func() (userChange, error)) {
	ctx := r.Context()
	id, err := pathID(r, "User")
	if err != nil {
		writeError(w, r, err)
		return
	}
	c, err := build()
	if err != nil {
		writeError(w, r, err)
		return
	}
	if r.Header.Get("If-Match") != "" {
		cur, err := h.svc.GetUser(ctx, id)
		if err == nil {
			err = checkIfMatch(r, cur.Modified)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	u, err := h.svc.ChangeUser(ctx, id, c)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.respondUser(w, r, http.StatusOK, u)
}

func (h *Handler) putUser(w http.ResponseWriter, r *http.Request, _ *session) {
	h.changeUser(w, r, func() (userChange, error) {
		body, err := readBody(w, r)
		if err != nil {
			return userChange{}, err
		}
		return userChangeFromBody(body)
	})
}

func (h *Handler) patchUser(w http.ResponseWriter, r *http.Request, _ *session) {
	h.changeUser(w, r, func() (userChange, error) {
		body, err := readBody(w, r)
		if err != nil {
			return userChange{}, err
		}
		ops, err := parsePatch(body)
		if err != nil {
			return userChange{}, err
		}
		var c userChange
		return c, c.applyOps(ops)
	})
}

// deleteUser deprovisions: the person is deactivated, never deleted.
func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request, _ *session) {
	ctx := r.Context()
	id, err := pathID(r, "User")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if r.Header.Get("If-Match") != "" {
		cur, err := h.svc.GetUser(ctx, id)
		if err == nil {
			err = checkIfMatch(r, cur.Modified)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	off := false
	if _, err := h.svc.ChangeUser(ctx, id, userChange{active: &off}); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listGroups(w http.ResponseWriter, r *http.Request, _ *session) {
	lq, err := listParams(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	groups, total, err := h.svc.ListGroups(r.Context(), lq)
	if err != nil {
		writeError(w, r, err)
		return
	}
	withMembers := !excludesMembers(r)
	res := make([]map[string]any, len(groups))
	for i, g := range groups {
		res[i] = h.groupJSON(r, g, withMembers)
	}
	writeList(w, lq, total, res)
}

func (h *Handler) respondGroup(w http.ResponseWriter, r *http.Request, status int, g Group) {
	w.Header().Set("ETag", etagOf(g.Modified))
	if status == http.StatusCreated {
		w.Header().Set("Location", h.base(r)+"/Groups/"+g.ID.String())
	}
	writeJSON(w, status, h.groupJSON(r, g, !excludesMembers(r)))
}

func (h *Handler) getGroup(w http.ResponseWriter, r *http.Request, _ *session) {
	id, err := pathID(r, "Group")
	if err != nil {
		writeError(w, r, err)
		return
	}
	g, err := h.svc.GetGroup(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.respondGroup(w, r, http.StatusOK, g)
}

func groupApplyBody(body map[string]any) func(*groupChange) error {
	return func(g *groupChange) error {
		for k, v := range body {
			switch k {
			case "schemas", "id", "meta":
				continue
			}
			if err := g.applyPath("replace", k, v); err != nil {
				return err
			}
		}
		return nil
	}
}

func (h *Handler) createGroup(w http.ResponseWriter, r *http.Request, _ *session) {
	body, err := readBody(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var c groupChange
	if err := groupApplyBody(body)(&c); err != nil {
		writeError(w, r, err)
		return
	}
	g, err := h.svc.CreateGroup(r.Context(), c)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.respondGroup(w, r, http.StatusCreated, g)
}

func (h *Handler) changeGroup(w http.ResponseWriter, r *http.Request, replace bool, apply func(*groupChange) error) {
	ctx := r.Context()
	id, err := pathID(r, "Group")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if r.Header.Get("If-Match") != "" {
		cur, err := h.svc.GetGroup(ctx, id)
		if err == nil {
			err = checkIfMatch(r, cur.Modified)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
	}
	g, err := h.svc.ChangeGroup(ctx, id, replace, apply)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.respondGroup(w, r, http.StatusOK, g)
}

func (h *Handler) putGroup(w http.ResponseWriter, r *http.Request, _ *session) {
	body, err := readBody(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.changeGroup(w, r, true, groupApplyBody(body))
}

func (h *Handler) patchGroup(w http.ResponseWriter, r *http.Request, _ *session) {
	body, err := readBody(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	ops, err := parsePatch(body)
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.changeGroup(w, r, false, func(g *groupChange) error { return g.applyOps(ops) })
}

func (h *Handler) deleteGroup(w http.ResponseWriter, r *http.Request, _ *session) {
	id, err := pathID(r, "Group")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.DeleteGroup(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// clampInt32 converts a paging value to the database's 32-bit integer, with
// explicit bounds on both sides.
func clampInt32(n int) int32 {
	if n < 0 {
		return 0
	}
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}
