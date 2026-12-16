package api

import (
	"context"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
)

// The grid endpoints are the contract for the spreadsheet engine (ADR-0013).
// Until the engine lands they answer 501, so clients can build against the
// schema and tell "not there yet" apart from a failure.
var errGridNotReady = clientError(http.StatusNotImplemented, "The spreadsheet engine is not available in this build yet.")

// RunGridQuery runs a grid analysis.
func (s *Server) RunGridQuery(context.Context, gen.RunGridQueryRequestObject) (gen.RunGridQueryResponseObject, error) {
	return nil, errGridNotReady
}

// CheckGridFormula type-checks one formula.
func (s *Server) CheckGridFormula(context.Context, gen.CheckGridFormulaRequestObject) (gen.CheckGridFormulaResponseObject, error) {
	return nil, errGridNotReady
}

// ListGridFunctions lists the formula function library.
func (s *Server) ListGridFunctions(context.Context, gen.ListGridFunctionsRequestObject) (gen.ListGridFunctionsResponseObject, error) {
	return nil, errGridNotReady
}
