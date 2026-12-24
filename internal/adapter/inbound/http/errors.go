package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/keyzerra/claude-code-router-go/internal/domain/message"
	"github.com/keyzerra/claude-code-router-go/internal/domain/provider"
	"github.com/keyzerra/claude-code-router-go/internal/port"
)

// errBadRequest menandai body permintaan yang tidak bisa dibaca.
var errBadRequest = errors.New("body permintaan tidak valid")

// Tipe error dalam format Anthropic.
const (
	errTypeInvalidRequest = "invalid_request_error"
	errTypeAuthentication = "authentication_error"
	errTypePermission     = "permission_error"
	errTypeAPI            = "api_error"
)

// classify memetakan error domain/application ke status HTTP.
func classify(err error) (status int, kind, msg string) {
	msg = err.Error()
	var perr *port.ProviderError
	switch {
	case errors.Is(err, errBadRequest),
		errors.Is(err, message.ErrMissingModel),
		errors.Is(err, message.ErrNoMessages),
		errors.Is(err, provider.ErrUnknownProvider),
		errors.Is(err, provider.ErrUnknownModel):
		return http.StatusBadRequest, errTypeInvalidRequest, msg
	case errors.As(err, &perr):
		status = perr.Status
		if status < 400 {
			status = http.StatusBadGateway
		}
		return status, errTypeAPI, msg
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, errTypeAPI, msg
	default:
		return http.StatusBadGateway, errTypeAPI, msg
	}
}

// writeError menulis error dalam format Anthropic:
// {"type":"error","error":{"type":"...","message":"..."}}
func writeError(w http.ResponseWriter, err error) {
	status, kind, msg := classify(err)
	writeErrorBody(w, status, kind, msg)
}

func writeErrorBody(w http.ResponseWriter, status int, kind, msg string) {
	writeJSON(w, status, map[string]any{
		"type":  "error",
		"error": map[string]string{"type": kind, "message": msg},
	})
}
