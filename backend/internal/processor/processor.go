package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"codily/internal/model"
)

type Result struct {
	Data json.RawMessage
}

// wrap an error with this to tell the worker to retry instead of fail permanently
type ErrRetryable struct {
	Cause error
}

func (e *ErrRetryable) Error() string {
	return fmt.Sprintf("retryable error: %v", e.Cause)
}

func (e *ErrRetryable) Unwrap() error { return e.Cause }

func Retryable(err error) error {
	return &ErrRetryable{Cause: err}
}

// errors.As so it handles wrapped errors correctly
func IsRetryable(err error) bool {
	var e *ErrRetryable
	return errors.As(err, &e)
}

type Handler interface {
	Process(ctx context.Context, job *model.Job) (*Result, error)
}

type Registry struct {
	handlers map[string]Handler
}

func NewRegistry() *Registry {
	return &Registry{handlers: make(map[string]Handler)}
}

func (r *Registry) Register(jobType string, h Handler) {
	r.handlers[jobType] = h
}

func (r *Registry) Get(jobType string) (Handler, bool) {
	h, ok := r.handlers[jobType]
	return h, ok
}

func DefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register("email", &EmailHandler{})
	r.Register("image_resize", &ImageResizeHandler{})
	r.Register("data_transform", &DataTransformHandler{})
	return r
}
