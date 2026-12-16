// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/semantic"
)

// Table is the result of a semantic query: one slice of cells per output
// column, dimensions first and then measures, as the semantic compiler
// orders them. Cells use the lossless QueryResult encoding (numbers, decimal
// strings, dates as strings, nil for NULL).
type Table struct {
	Data [][]any
	// Truncated reports that the executor stopped at its row limit.
	Truncated bool
}

// Rows is the number of rows.
func (t *Table) Rows() int {
	if t == nil || len(t.Data) == 0 {
		return 0
	}
	return len(t.Data[0])
}

// Executor runs a semantic query as one fixed subject and returns its rows.
// Implementations compile with the subject's data policies; see the package
// documentation.
type Executor interface {
	Run(ctx context.Context, q *semantic.Query) (*Table, error)
}

// ExecutorFunc adapts a function to Executor.
type ExecutorFunc func(ctx context.Context, q *semantic.Query) (*Table, error)

// Run implements Executor.
func (f ExecutorFunc) Run(ctx context.Context, q *semantic.Query) (*Table, error) { return f(ctx, q) }

// Errors reported to callers. They wrap semantic.ErrInvalidQuery where the
// request, not the data, is at fault.
var (
	// ErrNotAnalysable means a measure cannot be decomposed, for example a
	// distinct count or an average.
	ErrNotAnalysable = errors.New("insight: metric cannot be analysed")
	// ErrInvalidRequest is a malformed analysis request.
	ErrInvalidRequest = errors.New("insight: invalid request")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRequest, fmt.Sprintf(format, args...))
}

// ratOf converts a result cell to an exact rational. NULL counts as zero,
// which is what an empty aggregate means for sums and counts.
func ratOf(v any) (*big.Rat, error) {
	switch x := v.(type) {
	case nil:
		return new(big.Rat), nil
	case int64:
		return new(big.Rat).SetInt64(x), nil
	case int:
		return new(big.Rat).SetInt64(int64(x)), nil
	case float64:
		r := new(big.Rat)
		if r.SetFloat64(x) == nil {
			return nil, fmt.Errorf("insight: %v is not a finite number", x)
		}
		return r, nil
	case string:
		r, ok := new(big.Rat).SetString(strings.TrimSpace(x))
		if !ok {
			return nil, fmt.Errorf("insight: %q is not a number", x)
		}
		return r, nil
	}
	return nil, fmt.Errorf("insight: unsupported cell type %T", v)
}

// keyOf renders a dimension cell as a stable label.
func keyOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "(none)"
	case string:
		if x == "" {
			return "(empty)"
		}
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

// toFloat renders r for display.
func toFloat(r *big.Rat) float64 {
	f, _ := r.Float64()
	return f
}
