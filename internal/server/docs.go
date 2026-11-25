package server

import "github.com/aulansah/medikita-api/docs"

var openAPISpec = docs.OpenAPISpec

// swaggerUIPage menyajikan Swagger UI dari CDN dan membaca /openapi.yaml milik service ini.
const swaggerUIPage = `<!doctype html>
<html lang="id">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Medikita API — Dokumentasi</title>
    <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui.css" />
  </head>
  <body>
    <div id="swagger"></div>
    <script src="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui-bundle.js" crossorigin></script>
    <script>
      window.onload = () => {
        window.ui = SwaggerUIBundle({ url: "/openapi.yaml", dom_id: "#swagger", persistAuthorization: true });
      };
    </script>
  </body>
</html>`
