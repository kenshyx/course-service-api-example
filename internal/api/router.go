package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
	oapiecho "github.com/oapi-codegen/echo-middleware"
	slogecho "github.com/samber/slog-echo"

	"course-service/internal/store"
	"course-service/internal/tenant"
)

// NewRouter builds the Echo handler that serves the API. The pipeline for a
// resource request is:
//
//	echo base middleware (request id, recover) →
//	providerAuth (validate X-Provider-ID, bind tenant to ctx) →
//	OpenAPI request validator (body/params against the spec) →
//	generated strict handler → Server method → store
//
// The discovery routes (/healthz, /openapi.json, /docs) are registered on the
// root Echo and bypass the per-operation middleware.
func NewRouter(st *store.Store, logger *slog.Logger) (http.Handler, error) {
	spec, err := GetSpec()
	if err != nil {
		return nil, err
	}
	// Clear servers so the validator does not perform Host validation — routing
	// is Echo's job, not the validator's.
	spec.Servers = nil

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.HTTPErrorHandler = errorHandler

	// Middleware order (outermost first): tag the request, log it via slog,
	// then recover panics. slog-echo emits one structured access log per
	// request (method, path, status, latency, request id) through the shared
	// slog logger — client errors at WARN, server errors at ERROR.
	e.Use(
		echomw.RequestID(),
		slogecho.NewWithConfig(logger, slogecho.Config{
			DefaultLevel:     slog.LevelInfo,
			ClientErrorLevel: slog.LevelWarn,
			ServerErrorLevel: slog.LevelError,
			WithRequestID:    true,
			Filters:          []slogecho.Filter{slogecho.IgnorePath("/healthz")},
		}),
		echomw.Recover(),
	)

	// Open discovery routes.
	e.GET("/healthz", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.GET("/openapi.json", func(c echo.Context) error {
		return c.JSON(http.StatusOK, spec)
	})
	e.GET("/docs", func(c echo.Context) error {
		return c.HTMLBlob(http.StatusOK, swaggerUIHTML)
	})

	validator := oapiecho.OapiRequestValidatorWithOptions(spec, &oapiecho.Options{
		SilenceServersWarning: true,
		Options: openapi3filter.Options{
			// providerAuth (which runs first) already enforced the apiKey scheme.
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		},
	})

	// API group: auth runs before validation, so unauthenticated requests get
	// 401 without leaking which fields would have failed validation.
	api := e.Group("")
	api.Use(providerAuth, validator)

	RegisterHandlers(api, NewStrictHandler(NewServer(st), nil))

	return e, nil
}

// providerAuth validates the X-Provider-ID header and binds the tenant to the
// request context for the store's RLS scoping. Requests without a valid
// provider are rejected with 401 before any handler or validation runs.
func providerAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		id := c.Request().Header.Get("X-Provider-ID")
		switch {
		case id == "":
			return echo.NewHTTPError(http.StatusUnauthorized, "X-Provider-ID header is required")
		case !uuidRE.MatchString(id):
			return echo.NewHTTPError(http.StatusUnauthorized, "X-Provider-ID must be a valid UUID")
		}
		req := c.Request()
		c.SetRequest(req.WithContext(tenant.WithProviderID(req.Context(), id)))
		return next(c)
	}
}

// errorHandler renders transport-level errors (auth, validation, routing) using
// the spec's Error schema, so every error response — whether from a strict
// responder or from Echo itself — has the same shape.
func errorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	status := http.StatusInternalServerError
	message := "internal server error"

	var he *echo.HTTPError
	if errors.As(err, &he) {
		status = he.Code
		if m, ok := he.Message.(string); ok {
			message = m
		} else {
			message = http.StatusText(status)
		}
	}

	code := codeForStatus(status)
	_ = c.JSON(status, Error{Code: &code, Message: message})
}

// swaggerUIHTML renders Swagger UI from a CDN against /openapi.json.
var swaggerUIHTML = []byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8"><title>Course Service API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = () => { window.ui = SwaggerUIBundle({ url: '/openapi.json', dom_id: '#swagger-ui' }); };
  </script>
</body>
</html>`)
