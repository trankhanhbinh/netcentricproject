package catalogclient

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrInvalidArgument  = errors.New("catalog invalid argument")
	ErrNotFound         = errors.New("catalog manga not found")
	ErrUnavailable      = errors.New("catalog unavailable")
	ErrDeadlineExceeded = errors.New("catalog deadline exceeded")
	ErrInternal         = errors.New("catalog internal error")
)

type Error struct {
	Kind    error
	Code    codes.Code
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Kind == nil {
		return e.Message
	}
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Kind.Error(), e.Message)
	}
	return e.Kind.Error()
}

func (e *Error) Is(target error) bool {
	return target != nil && target == e.Kind
}

func (e *Error) Unwrap() error {
	return e.Err
}

func fromError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{
			Kind: ErrDeadlineExceeded, Code: codes.DeadlineExceeded,
			Message: "request timed out", Err: err,
		}
	}

	st, ok := status.FromError(err)
	if !ok {
		return &Error{
			Kind: ErrInternal, Code: codes.Unknown,
			Message: "unexpected catalog client error", Err: err,
		}
	}

	var kind error
	switch st.Code() {
	case codes.InvalidArgument:
		kind = ErrInvalidArgument
	case codes.NotFound:
		kind = ErrNotFound
	case codes.Unavailable:
		kind = ErrUnavailable
	case codes.DeadlineExceeded:
		kind = ErrDeadlineExceeded
	default:
		kind = ErrInternal
	}

	return &Error{Kind: kind, Code: st.Code(), Message: st.Message(), Err: err}
}
