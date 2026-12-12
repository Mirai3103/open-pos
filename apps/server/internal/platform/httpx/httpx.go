// Package httpx holds the Echo handler helpers every vertical slice shares:
// resolving the acting staff member, parsing path parameters and bodies, and
// writing results and mapped errors in the response envelope.
package httpx

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// Actor returns the authenticated staff member from the claims RequireAuth
// placed on the context.
func Actor(c echo.Context) (command.Actor, error) {
	claims := auth.GetStaff(c)
	if claims == nil {
		return command.Actor{}, fmt.Errorf("%w: unauthorized", response.ErrUnauthorized)
	}
	return command.Actor{StaffID: claims.StaffID, SessionID: claims.SessionID}, nil
}

// UUIDParam parses the named path parameter as a UUID.
func UUIDParam(c echo.Context, name string) (uuid.UUID, error) {
	val := c.Param(name)
	id, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: invalid %s UUID: %s", response.ErrInvalid, name, val)
	}
	return id, nil
}

// BindBody binds the request body into a new T.
func BindBody[T any](c echo.Context) (T, error) {
	var body T
	if err := c.Bind(&body); err != nil {
		return body, fmt.Errorf("%w: invalid request body: %s", response.ErrInvalid, err.Error())
	}
	return body, nil
}

// RequireRequestID rejects a missing idempotency request id.
func RequireRequestID(id uuid.UUID) error {
	if id == uuid.Nil {
		return fmt.Errorf("%w: request_id is required", response.ErrInvalid)
	}
	return nil
}

// SendResult writes data as 201 Created when status is 201 and as 200 OK
// otherwise.
func SendResult(c echo.Context, status int, data any) error {
	if status == http.StatusCreated {
		return response.Created(c, data)
	}
	return response.OK(c, data)
}

// PipelineErrors maps the sentinels the command pipeline returns for every
// slice. A slice's own mapper is tried first, so a slice that words one of
// these differently keeps its own row. response.ErrInvalid is deliberately not
// here: slices disagree on its code, so each keeps what it does today.
var PipelineErrors = response.ErrorMapper{
	{Target: command.ErrRequestConflict, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "REQUEST_CONFLICT"}},
	{Target: command.ErrForbidden, Spec: response.ErrorSpec{Status: http.StatusForbidden, Code: "FORBIDDEN"}},
	{Target: command.ErrUnauthorized, Spec: response.ErrorSpec{Status: http.StatusUnauthorized, Code: "UNAUTHORIZED"}},
	{Target: command.ErrInvalidStoredResult, Spec: response.ErrorSpec{
		Status: http.StatusInternalServerError, Code: "INVALID_STORED_RESULT", Message: "an unexpected error occurred",
	}},
}

// SendError writes err after mapping it through the slice's mapper, then the
// shared PipelineErrors, so a slice row always wins. What neither maps is left
// for response.Error's shared handling. A nil mapper skips the slice step.
func SendError(c echo.Context, err error, mapErr func(error) error) error {
	if mapErr != nil {
		err = mapErr(err)
	}
	return response.Error(c, PipelineErrors.Map(err))
}

// CommandBody is a JSON command body. Every one carries the idempotency
// request id the command pipeline keys on.
type CommandBody interface {
	IdempotencyKey() uuid.UUID
}

// BindCommand resolves the actor, parses the named UUID path parameters, binds
// the JSON body, and requires its request id. The steps run in that order, so
// a request with several faults always reports the same one.
func BindCommand[B CommandBody](c echo.Context, params ...string) (command.Actor, []uuid.UUID, B, error) {
	var body B
	actor, err := Actor(c)
	if err != nil {
		return actor, nil, body, err
	}
	ids := make([]uuid.UUID, len(params))
	for i, name := range params {
		if ids[i], err = UUIDParam(c, name); err != nil {
			return actor, nil, body, err
		}
	}
	if body, err = BindBody[B](c); err != nil {
		return actor, nil, body, err
	}
	if err := RequireRequestID(body.IdempotencyKey()); err != nil {
		return actor, nil, body, err
	}
	return actor, ids, body, nil
}

// SendCommand runs a command handler and writes its result with the status
// the handler chose (201 for a creation, 200 otherwise). Errors go through
// SendError with the slice's mapper.
func SendCommand[C, R any](c echo.Context, mapErr func(error) error, actor command.Actor,
	handle func(context.Context, command.Actor, C) (int, R, error), cmd C,
) error {
	status, res, err := handle(c.Request().Context(), actor, cmd)
	if err != nil {
		return SendError(c, err, mapErr)
	}
	return SendResult(c, status, res)
}

// SendRead resolves the actor, runs a read handler, and writes its result.
// Errors go through SendError with the slice's mapper.
func SendRead[R any](c echo.Context, mapErr func(error) error, handle func(context.Context, command.Actor) (R, error)) error {
	actor, err := Actor(c)
	if err != nil {
		return SendError(c, err, mapErr)
	}
	res, err := handle(c.Request().Context(), actor)
	if err != nil {
		return SendError(c, err, mapErr)
	}
	return response.OK(c, res)
}
