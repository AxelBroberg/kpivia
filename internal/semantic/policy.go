// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package semantic

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Row- and column-level security (#32). Administrators define policies
// apart from models, so that model editors cannot weaken them. The compiler
// is the single enforcement point: every semantic query, from the builder,
// the API, dashboards or alerts, is compiled with the caller's Principal and
// the policies, and the resulting SQL carries the row filters as bound
// parameters, so cached results (keyed by Compiled.CacheKey) can never be
// shared across users the policies treat differently.
//
// Semantics, chosen to fail closed:
//   - Row policies on a model apply whenever the model takes part in a query
//     (selected, filtered, or joined to reach another model). All applicable
//     policies are ANDed. A user attribute the principal lacks matches no rows.
//   - Column policies mask (NULL) or deny dimensions. Filtering, segmenting or
//     aggregating on a protected column is denied either way, because
//     filters reveal values. Protection follows source columns: anything
//     computed from a protected column is protected too.
//   - Principal.Unrestricted (administrators) and exempt groups bypass
//     policies.

// ErrPolicyDenied is wrapped by errors caused by a column policy. The API
// maps it to 403.
var ErrPolicyDenied = errors.New("semantic: not permitted by data policy")

// Principal is the user a query runs for.
type Principal struct {
	UserID string
	Groups []string
	// Attributes are the user's attributes for row policies, for example
	// "region": ["EU"]. Values are strings; they are converted to the
	// dimension's type.
	Attributes map[string][]string
	// Unrestricted bypasses all policies (administrators).
	Unrestricted bool
}

// PolicySet is all row and column policies of an installation.
type PolicySet struct {
	Rows    []*RowPolicy    `json:"row_policies,omitempty" yaml:"row_policies,omitempty"`
	Columns []*ColumnPolicy `json:"column_policies,omitempty" yaml:"column_policies,omitempty"`
}

// RowPolicy restricts which rows of a model a principal can see.
type RowPolicy struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Model       string `json:"model" yaml:"model"`
	// Groups limits the policy to members of these groups; empty means
	// everyone. ExemptGroups are never restricted by it.
	Groups       []string `json:"groups,omitempty" yaml:"groups,omitempty"`
	ExemptGroups []string `json:"exempt_groups,omitempty" yaml:"exempt_groups,omitempty"`
	// Filters are ANDed.
	Filters []*PolicyFilter `json:"filters" yaml:"filters"`
}

// PolicyFilter is a row filter with fixed values or values from a user
// attribute.
type PolicyFilter struct {
	// Dimension of the policy's model, or "model.dimension" of a joined model.
	Dimension string   `json:"dimension" yaml:"dimension"`
	Op        FilterOp `json:"op" yaml:"op"`
	Values    []any    `json:"values,omitempty" yaml:"values,omitempty"`
	// UserAttribute takes the values from the principal's attribute; Op must
	// then be eq, in, neq or not_in.
	UserAttribute string `json:"user_attribute,omitempty" yaml:"user_attribute,omitempty"`
}

// ColumnPolicy masks or denies dimensions.
type ColumnPolicy struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	// Model limits the policy to one model; empty means every model (useful
	// with PII).
	Model string `json:"model,omitempty" yaml:"model,omitempty"`
	// Dimensions names dimensions of Model; PII selects dimensions tagged
	// with these kinds. At least one of them is required.
	Dimensions   []string     `json:"dimensions,omitempty" yaml:"dimensions,omitempty"`
	PII          []PIIKind    `json:"pii,omitempty" yaml:"pii,omitempty"`
	Action       ColumnAction `json:"action" yaml:"action"`
	Groups       []string     `json:"groups,omitempty" yaml:"groups,omitempty"`
	ExemptGroups []string     `json:"exempt_groups,omitempty" yaml:"exempt_groups,omitempty"`
}

// ColumnAction is what a column policy does.
type ColumnAction string

// Column actions.
const (
	// ColumnMask returns NULL for the dimension.
	ColumnMask ColumnAction = "mask"
	// ColumnDeny rejects queries that select the dimension.
	ColumnDeny ColumnAction = "deny"
)

func appliesTo(groups, exempt []string, p *Principal) bool {
	if p.Unrestricted {
		return false
	}
	if inAnyGroup(exempt, p) {
		return false
	}
	return len(groups) == 0 || inAnyGroup(groups, p)
}

// inAnyGroup reports whether p is in one of groups. Group names compare
// case-insensitively, as they are unique case-insensitively.
func inAnyGroup(groups []string, p *Principal) bool {
	for _, g := range p.Groups {
		for _, x := range groups {
			if strings.EqualFold(g, x) {
				return true
			}
		}
	}
	return false
}

// Applies reports whether the row policy restricts p.
func (rp *RowPolicy) Applies(p *Principal) bool { return appliesTo(rp.Groups, rp.ExemptGroups, p) }

// Applies reports whether the column policy restricts p.
func (cp *ColumnPolicy) Applies(p *Principal) bool { return appliesTo(cp.Groups, cp.ExemptGroups, p) }

// covers reports whether the column policy protects dimension d of model m.
func (cp *ColumnPolicy) covers(m *Model, d *Dimension) bool {
	if cp.Model != "" && cp.Model != m.Name {
		return false
	}
	return slices.Contains(cp.Dimensions, d.Name) || (d.PII != PIINone && slices.Contains(cp.PII, d.PII))
}

// Restricts reports whether any policy restricts p on data source ds. The
// SQL editor must not run raw SQL for p on ds when it does, because raw SQL
// would bypass the policies.
func Restricts(proj *Project, ps *PolicySet, p *Principal, ds string) bool {
	if ps == nil {
		return false
	}
	if p == nil {
		return true
	}
	for _, rp := range ps.Rows {
		if m := proj.Model(rp.Model); m != nil && m.DataSource == ds && rp.Applies(p) {
			return true
		}
	}
	for _, cp := range ps.Columns {
		if !cp.Applies(p) {
			continue
		}
		for _, m := range proj.Models {
			if m.DataSource != ds {
				continue
			}
			for _, d := range m.Dimensions {
				if cp.covers(m, d) {
					return true
				}
			}
		}
	}
	return false
}

// ValidatePolicies checks policies against a project.
func ValidatePolicies(proj *Project, ps *PolicySet) Issues {
	v := &validator{p: proj}
	names := map[string]bool{}
	claim := func(path, name string) {
		v.name(path+".name", "policy", name)
		if names[name] {
			v.errorf(path+".name", "duplicate policy name %q", name)
		}
		names[name] = true
	}
	for i, rp := range ps.Rows {
		path := fmt.Sprintf("row_policies[%d]", i)
		if rp == nil {
			v.errorf(path, "empty policy")
			continue
		}
		claim(path, rp.Name)
		m := proj.Model(rp.Model)
		if m == nil {
			v.errorf(path+".model", "unknown model %q%s", rp.Model, suggest(rp.Model, v.modelNames()))
			continue
		}
		if len(rp.Filters) == 0 {
			v.errorf(path+".filters", "a row policy needs at least one filter")
		}
		for k, pf := range rp.Filters {
			fp := fmt.Sprintf("%s.filters[%d]", path, k)
			if pf == nil {
				v.errorf(fp, "empty filter")
				continue
			}
			if pf.UserAttribute == "" {
				v.filter(fp, m, &Filter{Dimension: pf.Dimension, Op: pf.Op, Values: pf.Values})
				continue
			}
			if len(pf.Values) > 0 {
				v.errorf(fp, "set either values or user_attribute, not both")
			}
			switch pf.Op {
			case OpEq, OpIn, OpNeq, OpNotIn:
			default:
				v.errorf(fp+".op", "with user_attribute, op must be eq, in, neq or not_in")
			}
			if !ValidName(pf.UserAttribute) {
				v.errorf(fp+".user_attribute", "invalid attribute name %q", pf.UserAttribute)
			}
			// Check the dimension reference with a placeholder value.
			v.filter(fp, m, &Filter{Dimension: pf.Dimension, Op: OpIsNull})
		}
	}
	for i, cp := range ps.Columns {
		path := fmt.Sprintf("column_policies[%d]", i)
		if cp == nil {
			v.errorf(path, "empty policy")
			continue
		}
		claim(path, cp.Name)
		switch cp.Action {
		case ColumnMask, ColumnDeny:
		default:
			v.errorf(path+".action", "action must be mask or deny")
		}
		if len(cp.Dimensions) == 0 && len(cp.PII) == 0 {
			v.errorf(path, "name dimensions or pii kinds to protect")
		}
		for k, kind := range cp.PII {
			if !slices.Contains(PIIKinds, kind) {
				v.errorf(fmt.Sprintf("%s.pii[%d]", path, k), "unknown PII kind %q", kind)
			}
		}
		var m *Model
		if cp.Model != "" {
			if m = proj.Model(cp.Model); m == nil {
				v.errorf(path+".model", "unknown model %q%s", cp.Model, suggest(cp.Model, v.modelNames()))
				continue
			}
		} else if len(cp.Dimensions) > 0 {
			v.errorf(path+".model", "dimensions need a model")
		}
		for k, d := range cp.Dimensions {
			if m != nil && m.Dimension(d) == nil {
				v.errorf(fmt.Sprintf("%s.dimensions[%d]", path, k), "unknown dimension %q in model %q%s", d, m.Name, suggest(d, fieldNames(m.Dimensions)))
			}
		}
	}
	return v.issues
}

// CacheKey identifies a compiled query's result: the data source, the SQL
// and the bound values. Row policies are part of the SQL and values, so two
// principals share a key only when they would see the same rows.
func (c *Compiled) CacheKey() string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(c.DataSource)
	_ = enc.Encode(c.SQL)
	for _, a := range c.Args {
		_ = enc.Encode(fmt.Sprintf("%T", a))
		_ = enc.Encode(a)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// policyGuard applies policies during one compilation.
type policyGuard struct {
	p        *Principal
	ps       *PolicySet
	masked   map[*Dimension]ColumnAction
	colsByMd map[*Model]map[string]ColumnAction // protected source columns
}

func newPolicyGuard(proj *Project, ps *PolicySet, p *Principal) (*policyGuard, error) {
	if ps == nil {
		return nil, nil
	}
	if p == nil {
		return nil, errors.New("semantic: policies are set but no principal was given")
	}
	g := &policyGuard{p: p, ps: ps, masked: map[*Dimension]ColumnAction{}, colsByMd: map[*Model]map[string]ColumnAction{}}
	stronger := func(a, b ColumnAction) ColumnAction {
		if a == ColumnDeny || b == ColumnDeny {
			return ColumnDeny
		}
		return ColumnMask
	}
	for _, cp := range ps.Columns {
		if !cp.Applies(p) {
			continue
		}
		for _, m := range proj.Models {
			for _, d := range m.Dimensions {
				if !cp.covers(m, d) {
					continue
				}
				g.masked[d] = stronger(g.masked[d], cp.Action)
				cols := g.colsByMd[m]
				if cols == nil {
					cols = map[string]ColumnAction{}
					g.colsByMd[m] = cols
				}
				for _, col := range sourceColumns(d.SourceColumn(), d.Expr) {
					cols[col] = stronger(cols[col], cp.Action)
				}
			}
		}
	}
	// Protection follows source columns: other dimensions reading a
	// protected column are protected too.
	for m, cols := range g.colsByMd {
		for _, d := range m.Dimensions {
			for _, col := range sourceColumns(d.SourceColumn(), d.Expr) {
				if a, ok := cols[col]; ok {
					g.masked[d] = stronger(g.masked[d], a)
				}
			}
		}
	}
	return g, nil
}

func sourceColumns(column, expr string) []string {
	if expr != "" {
		return ExprRefs(expr)
	}
	if column != "" {
		return []string{column}
	}
	return nil
}

// dimAction returns the column action for a dimension, or "".
func (g *policyGuard) dimAction(d *Dimension) ColumnAction {
	if g == nil {
		return ""
	}
	return g.masked[d]
}

// checkFilterDim rejects filtering on a protected dimension.
func (g *policyGuard) checkFilterDim(f field) error {
	if g.dimAction(f.dim) != "" {
		return fmt.Errorf("%w: filtering on %q", ErrPolicyDenied, f.name)
	}
	return nil
}

// checkMeasure rejects aggregating a protected column, or filtering a
// measure on a protected dimension.
func (c *compiler) checkMeasure(f field) error {
	g := c.guard
	if g == nil || f.meas == nil {
		return nil
	}
	cols := g.colsByMd[f.model]
	for _, col := range sourceColumns(f.meas.Column, f.meas.Expr) {
		if _, ok := cols[col]; ok {
			return fmt.Errorf("%w: measure %q aggregates a protected column", ErrPolicyDenied, f.name)
		}
	}
	for _, mf := range f.meas.Filters {
		ff, err := c.resolveIn(f.model, mf.Dimension)
		if err != nil {
			return err
		}
		if g.dimAction(ff.dim) != "" {
			return fmt.Errorf("%w: measure %q filters on a protected dimension", ErrPolicyDenied, f.name)
		}
	}
	return nil
}

// policyCond is one filter of a row policy, resolved for a subquery.
type policyCond struct {
	policy *RowPolicy
	filter *PolicyFilter
	f      field
}

// falseCond matches no rows in every dialect.
const falseCond = "(1 = 0)"

// policyCondition renders a row policy filter. Values, fixed or from the
// principal's attributes, are bound parameters. A missing or empty
// attribute matches no rows, whatever the operator (fail closed).
func (c *compiler) policyCondition(pc policyCond) (string, error) {
	pf := pc.filter
	e, err := c.dimExpr(pc.f.model, pc.f.dim)
	if err != nil {
		return "", err
	}
	if pf.UserAttribute == "" {
		vals, err := checkFilter(pf.Dimension, pc.f, pf.Op, pf.Values)
		if err != nil {
			return "", fmt.Errorf("%w: row policy %q: %w", ErrPolicyDenied, pc.policy.Name, err)
		}
		return c.condition(e, pf.Op, vals)
	}
	raw := c.guard.p.Attributes[pf.UserAttribute]
	if len(raw) == 0 {
		return falseCond, nil
	}
	vals, err := attributeValues(raw, pc.f.dim.Type)
	if err != nil {
		return "", fmt.Errorf("%w: row policy %q: user attribute %q: %w", ErrPolicyDenied, pc.policy.Name, pf.UserAttribute, err)
	}
	op := OpIn
	if pf.Op == OpNeq || pf.Op == OpNotIn {
		op = OpNotIn
	}
	return c.condition(e, op, vals)
}

// rowPolicies returns the applicable row policies for model m.
func (g *policyGuard) rowPolicies(m *Model) []*RowPolicy {
	if g == nil {
		return nil
	}
	var out []*RowPolicy
	for _, rp := range g.ps.Rows {
		if rp.Model == m.Name && rp.Applies(g.p) {
			out = append(out, rp)
		}
	}
	return out
}

// attributeValues converts a principal's attribute values to the type of d.
func attributeValues(vals []string, typ DataType) ([]any, error) {
	out := make([]any, 0, len(vals))
	for _, s := range vals {
		var v any = s
		switch {
		case typ == TypeInteger:
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("attribute value %q is not an integer", s)
			}
			v = n
		case typ.Numeric():
			n, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("attribute value %q is not a number", s)
			}
			v = n
		case typ == TypeBoolean:
			b, err := strconv.ParseBool(s)
			if err != nil {
				return nil, fmt.Errorf("attribute value %q is not a boolean", s)
			}
			v = b
		}
		n, err := normaliseValue(v, typ)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// DeniedForEveryone returns the source columns of model m that a column
// policy denies to every principal: a deny policy without groups and without
// exempt groups. An extract never stores them (ADR-0010). Columns are
// returned in the case the model uses, without duplicates.
func DeniedForEveryone(ps *PolicySet, m *Model) []string {
	if ps == nil || m == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, cp := range ps.Columns {
		if cp.Action != ColumnDeny || len(cp.Groups) > 0 || len(cp.ExemptGroups) > 0 {
			continue
		}
		for _, d := range m.Dimensions {
			if !cp.covers(m, d) {
				continue
			}
			for _, col := range sourceColumns(d.SourceColumn(), d.Expr) {
				if !seen[strings.ToLower(col)] {
					seen[strings.ToLower(col)] = true
					out = append(out, col)
				}
			}
		}
	}
	return out
}
