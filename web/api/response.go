package api

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// ErrorCode represents standard API error codes
type ErrorCode string

const (
	ErrorBadRequest          ErrorCode = "BAD_REQUEST"
	ErrorUnauthorized        ErrorCode = "UNAUTHORIZED"
	ErrorForbidden           ErrorCode = "FORBIDDEN"
	ErrorNotFound            ErrorCode = "NOT_FOUND"
	ErrorConflict            ErrorCode = "CONFLICT"
	ErrorInternalServerError ErrorCode = "INTERNAL_SERVER_ERROR"
	ErrorValidation          ErrorCode = "VALIDATION_ERROR"
	ErrorRedirected          ErrorCode = "REDIRECTED"
)

// Error represents a standardized API error
type Error struct {
	Code     ErrorCode `json:"code"`
	Message  string    `json:"message"`
	Details  any       `json:"details,omitempty"`
	Redirect string    `json:"redirect,omitempty"` // Optional redirect URL for errors that require user action
}

// ResponseMeta contains metadata about the response
type ResponseMeta struct {
	Success bool   `json:"success"`
	TraceID string `json:"trace_id,omitempty"`
}

// PaginationMeta contains pagination information
type PaginationMeta struct {
	CurrentPage int   `json:"current_page"`
	TotalPages  int   `json:"total_pages"`
	PerPage     int   `json:"per_page"`
	TotalItems  int64 `json:"total_items"`
	HasNext     bool  `json:"has_next"`
	HasPrev     bool  `json:"has_prev"`
}

// Response is a generic API response structure
type Response[T any] struct {
	Meta       ResponseMeta    `json:"meta"`
	Data       T               `json:"data"`
	Error      *Error          `json:"error,omitempty"`
	Pagination *PaginationMeta `json:"pagination,omitempty"`
}

// Output is what an operation returns: a Response as its body.
type Output[T any] struct {
	Body Response[T]
}

// PageQuery is the page asked for in the "p" query parameter, from 1.
type PageQuery struct {
	P int `query:"p" doc:"Page number, from 1"`
}

// PageNumber is the page asked for, from 1.
func (q PageQuery) PageNumber() int {
	return max(q.P, 1)
}

// NewSuccessResponse creates a new successful response with data
func NewSuccessResponse[T any](data T) Response[T] {
	return Response[T]{
		Meta: ResponseMeta{
			Success: true,
		},
		Data: data,
	}
}

// NewPagination describes page number (from 1) of size items out of total.
func NewPagination(number, size int, total int64) *PaginationMeta {
	pages := int((total + int64(size) - 1) / int64(size))
	return &PaginationMeta{
		CurrentPage: number,
		TotalPages:  pages,
		PerPage:     size,
		TotalItems:  total,
		HasNext:     number < pages,
		HasPrev:     number > 1,
	}
}

// NewPaginatedResponse creates a new successful paginated response
func NewPaginatedResponse[T any](data T, pagination *PaginationMeta) Response[T] {
	resp := NewSuccessResponse(data)
	resp.Pagination = pagination
	return resp
}

// NewErrorResponse creates a new error response
func NewErrorResponse[T any](code ErrorCode, message string) Response[T] {
	return Response[T]{
		Meta: ResponseMeta{
			Success: false,
		},
		Error: &Error{
			Code:    code,
			Message: message,
		},
	}
}

// NewRedirectErrorResponse creates a new error response with a redirect URL
func NewRedirectErrorResponse[T any](code ErrorCode, message, redirect string) Response[T] {
	resp := NewErrorResponse[T](code, message)
	resp.Error.Redirect = redirect
	return resp
}

// WithTraceID adds a trace ID to the response
func (r Response[T]) WithTraceID(traceID string) Response[T] {
	r.Meta.TraceID = traceID
	return r
}

// WithErrorDetails adds details to an error response
func (r Response[T]) WithErrorDetails(details any) Response[T] {
	if r.Error != nil {
		r.Error.Details = details
	}
	return r
}

// OK is a successful response with data.
func OK[T any](data T) *Output[T] {
	return &Output[T]{Body: NewSuccessResponse(data)}
}

// Paginated is a successful paginated response.
func Paginated[T any](data T, pagination *PaginationMeta) *Output[T] {
	return &Output[T]{Body: NewPaginatedResponse(data, pagination)}
}

// StatusError is an error response: returned from an operation, huma writes
// it with its status and the Response envelope as body.
type StatusError struct {
	status int
	Response[any]
}

func (e *StatusError) Error() string  { return e.Response.Error.Message }
func (e *StatusError) GetStatus() int { return e.status }

// NewStatusError is an error response with status, code and message.
func NewStatusError(status int, code ErrorCode, message string) *StatusError {
	return &StatusError{status: status, Response: NewErrorResponse[any](code, message)}
}

func init() {
	// Errors huma makes itself (validation, unparsable bodies, unexpected
	// handler errors) use the same envelope as ours.
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		e := NewStatusError(status, codeForStatus(status), msg)
		var details []*huma.ErrorDetail
		for _, err := range errs {
			var d huma.ErrorDetailer
			switch {
			case err == nil:
			case errors.As(err, &d):
				details = append(details, d.ErrorDetail())
			default:
				details = append(details, &huma.ErrorDetail{Message: err.Error()})
			}
		}
		if len(details) > 0 && status != http.StatusInternalServerError {
			e.Response = e.Response.WithErrorDetails(details)
		}
		return e
	}
}

func codeForStatus(status int) ErrorCode {
	switch status {
	case http.StatusBadRequest:
		return ErrorBadRequest
	case http.StatusUnauthorized:
		return ErrorUnauthorized
	case http.StatusForbidden:
		return ErrorForbidden
	case http.StatusNotFound:
		return ErrorNotFound
	case http.StatusConflict:
		return ErrorConflict
	case http.StatusUnprocessableEntity:
		return ErrorValidation
	default:
		if status < 500 {
			return ErrorBadRequest
		}
		return ErrorInternalServerError
	}
}

// BadRequest is a 400 Bad Request error response
func BadRequest(message string) error {
	return NewStatusError(http.StatusBadRequest, ErrorBadRequest, message)
}

// Unauthorized is a 401 Unauthorized error response
func Unauthorized(message string) error {
	if message == "" {
		message = "Authentication required"
	}
	return NewStatusError(http.StatusUnauthorized, ErrorUnauthorized, message)
}

// Forbidden is a 403 Forbidden error response
func Forbidden(message string) error {
	if message == "" {
		message = "You don't have permission to access this resource"
	}
	return NewStatusError(http.StatusForbidden, ErrorForbidden, message)
}

// NotFound is a 404 Not Found error response
func NotFound(message string) error {
	if message == "" {
		message = "Resource not found"
	}
	return NewStatusError(http.StatusNotFound, ErrorNotFound, message)
}

// Conflict is a 409 Conflict error response
func Conflict(message string) error {
	return NewStatusError(http.StatusConflict, ErrorConflict, message)
}

// InternalError is a 500 Internal Server Error response
func InternalError(message string) error {
	if message == "" {
		message = "Internal server error"
	}
	return NewStatusError(http.StatusInternalServerError, ErrorInternalServerError, message)
}

// ValidationError is a 422 Unprocessable Entity error response with validation details
func ValidationError(message string, details any) error {
	e := NewStatusError(http.StatusUnprocessableEntity, ErrorValidation, message)
	e.Response = e.Response.WithErrorDetails(details)
	return e
}

// Redirect is a 401 Unauthorized error response sending the client to
// redirectURL to log in
func Redirect(redirectURL string) *StatusError {
	return &StatusError{
		status:   http.StatusUnauthorized,
		Response: NewRedirectErrorResponse[any](ErrorUnauthorized, "Redirecting to login", redirectURL),
	}
}

// OkRedirect is a 200 OK response sending the client to redirectURL
func OkRedirect(redirectURL string) *Output[any] {
	return &Output[any]{Body: NewRedirectErrorResponse[any](ErrorRedirected, "Redirecting to login", redirectURL)}
}
