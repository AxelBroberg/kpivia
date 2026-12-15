module github.com/AxelBroberg/kpivia

go 1.26.0

toolchain go1.26.12

// Keep the Go tool away from JavaScript dependencies, some of which ship .go files.
ignore ./web/node_modules

require github.com/oapi-codegen/runtime v1.10.0

require (
	github.com/apapsch/go-jsonmerge/v2 v2.0.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
)
