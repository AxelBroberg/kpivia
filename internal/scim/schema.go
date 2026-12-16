// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package scim

import (
	"net/http"
	"strings"
)

// attribute builds the definition of a schema attribute (RFC 7643 section 7).
func attribute(name, typ, desc string, opts ...func(map[string]any)) map[string]any {
	a := map[string]any{
		"name": name, "type": typ, "multiValued": false, "description": desc, "required": false,
		"caseExact": false, "mutability": "readWrite", "returned": "default", "uniqueness": "none",
	}
	for _, o := range opts {
		o(a)
	}
	return a
}

func with(k string, v any) func(map[string]any) { return func(a map[string]any) { a[k] = v } }

func sub(attrs ...map[string]any) func(map[string]any) {
	return with("subAttributes", attrs)
}

func (h *Handler) schemaDocs(r *http.Request) map[string]map[string]any {
	loc := func(id string) map[string]any {
		return map[string]any{"resourceType": "Schema", "location": h.base(r) + "/Schemas/" + id}
	}
	user := map[string]any{
		"id": schemaUser, "name": "User", "description": "A person who can sign in to Kpivia through single sign-on.", "meta": loc(schemaUser),
		"attributes": []map[string]any{
			attribute("userName", "string", "The person's email address; unique.", with("required", true), with("uniqueness", "server")),
			attribute("externalId", "string", "The identity provider's identifier of the person.", with("caseExact", true)),
			attribute("displayName", "string", "The name shown in Kpivia."),
			attribute("name", "complex", "The person's name.", sub(
				attribute("formatted", "string", "The full name."),
				attribute("givenName", "string", "The given name (used only to compose the display name)."),
				attribute("familyName", "string", "The family name (used only to compose the display name)."),
			)),
			attribute("emails", "complex", "Email addresses; the work address becomes the userName.", with("multiValued", true), sub(
				attribute("value", "string", "The address."),
				attribute("type", "string", "work."),
				attribute("primary", "boolean", "Whether this is the primary address."),
			)),
			attribute("active", "boolean", "Whether the person may sign in. false deactivates them and ends their sessions and API tokens."),
			attribute("groups", "complex", "The groups of the person, created through SCIM.", with("multiValued", true), with("mutability", "readOnly"), sub(
				attribute("value", "string", "The group id.", with("mutability", "readOnly")),
				attribute("display", "string", "The group name.", with("mutability", "readOnly")),
				attribute("$ref", "reference", "The group's URI.", with("mutability", "readOnly")),
				attribute("type", "string", "direct.", with("mutability", "readOnly")),
			)),
		},
	}
	group := map[string]any{
		"id": schemaGroup, "name": "Group", "description": "A group of people, managed by the identity provider.", "meta": loc(schemaGroup),
		"attributes": []map[string]any{
			attribute("displayName", "string", "The group name; unique.", with("required", true), with("uniqueness", "server")),
			attribute("externalId", "string", "The identity provider's identifier of the group.", with("caseExact", true)),
			attribute("members", "complex", "The people in the group.", with("multiValued", true), sub(
				attribute("value", "string", "The user id.", with("caseExact", true)),
				attribute("display", "string", "The person's name.", with("mutability", "readOnly")),
				attribute("$ref", "reference", "The user's URI.", with("mutability", "readOnly")),
				attribute("type", "string", "User.", with("mutability", "readOnly")),
			)),
		},
	}
	return map[string]map[string]any{schemaUser: user, schemaGroup: group}
}

func (h *Handler) resourceTypeDocs(r *http.Request) map[string]map[string]any {
	mk := func(id, name, endpoint, schema, desc string) map[string]any {
		return map[string]any{
			"schemas": []string{schemaResType}, "id": id, "name": name, "endpoint": endpoint, "description": desc,
			"schema": schema, "schemaExtensions": []any{},
			"meta": map[string]any{"resourceType": "ResourceType", "location": h.base(r) + "/ResourceTypes/" + id},
		}
	}
	return map[string]map[string]any{
		"User":  mk("User", "User", "/Users", schemaUser, "People provisioned into Kpivia."),
		"Group": mk("Group", "Group", "/Groups", schemaGroup, "Groups of people."),
	}
}

func (h *Handler) serviceProviderConfig(w http.ResponseWriter, r *http.Request, _ *session) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schemas":          []string{schemaSPConfig},
		"documentationUri": "https://github.com/AxelBroberg/kpivia/blob/main/docs/operations/scim.md",
		"patch":            map[string]any{"supported": true},
		"bulk":             map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":           map[string]any{"supported": true, "maxResults": maxCount},
		"changePassword":   map[string]any{"supported": false},
		"sort":             map[string]any{"supported": false},
		"etag":             map[string]any{"supported": true},
		"authenticationSchemes": []map[string]any{{
			"type": "oauthbearertoken", "name": "SCIM bearer token", "primary": true,
			"description": "A token that an administrator creates in the admin console, sent as Authorization: Bearer.",
			"specUri":     "https://www.rfc-editor.org/info/rfc6750",
		}},
		"meta": map[string]any{"resourceType": "ServiceProviderConfig", "location": h.base(r) + "/ServiceProviderConfig"},
	})
}

func (h *Handler) resourceTypes(w http.ResponseWriter, r *http.Request, _ *session) {
	docs := h.resourceTypeDocs(r)
	writeList(w, ListQuery{Start: 1}, 2, []map[string]any{docs["User"], docs["Group"]})
}

func (h *Handler) resourceType(w http.ResponseWriter, r *http.Request, _ *session) {
	for k, doc := range h.resourceTypeDocs(r) {
		if strings.EqualFold(k, r.PathValue("id")) {
			writeJSON(w, http.StatusOK, doc)
			return
		}
	}
	writeError(w, r, errNotFound("ResourceType"))
}

func (h *Handler) schemas(w http.ResponseWriter, r *http.Request, _ *session) {
	docs := h.schemaDocs(r)
	writeList(w, ListQuery{Start: 1}, 2, []map[string]any{docs[schemaUser], docs[schemaGroup]})
}

func (h *Handler) schema(w http.ResponseWriter, r *http.Request, _ *session) {
	if doc, ok := h.schemaDocs(r)[r.PathValue("id")]; ok {
		writeJSON(w, http.StatusOK, doc)
		return
	}
	writeError(w, r, errNotFound("Schema"))
}
