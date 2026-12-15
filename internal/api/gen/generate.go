// Package gen contains code generated from api/openapi.yaml by oapi-codegen.
//
// Do not edit *.gen.go by hand: change the spec and run `make generate`.
package gen

//go:generate go tool -modfile=../../../tools/go.mod oapi-codegen -config oapi-codegen.yaml ../../../api/openapi.yaml
//go:generate go run ./permgen ../../../api/openapi.yaml permissions.gen.go
