// Package docs menyimpan kontrak OpenAPI. Spesifikasi ditulis tangan (contract first)
// lalu di-embed, jadi dokumentasi ikut terbawa di dalam binary dan image Docker.
package docs

import _ "embed"

//go:embed openapi.yaml
var OpenAPISpec []byte
