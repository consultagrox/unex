// Package assets embebe las plantillas html/template y los archivos estaticos
// (htmx, extension SSE, CSS) para que el binario sea autocontenido.
package assets

import "embed"

// FS contiene templates/*.html y static/*.
//
//go:embed templates static
var FS embed.FS
