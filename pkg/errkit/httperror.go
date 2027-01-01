package errkit

import (
	"errors"
	"fmt"
	"net/http"
)

// DefaultMessage is the client message of an error that has no message of its own.
const DefaultMessage = "internal server error"

type HTTPError struct {
	HTTPCode int
	Message  string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("[%d] %s", e.HTTPCode, e.Message)
}

func GetHTTPError(err error) *HTTPError {
	httpErr := &HTTPError{
		HTTPCode: http.StatusInternalServerError,
		Message:  DefaultMessage,
	}

	errors.As(err, &httpErr)

	return httpErr
}

func SetMessage(err error, message string) error {
	httpErr := GetHTTPError(err)

	return WrapE(
		err,
		&HTTPError{
			HTTPCode: httpErr.HTTPCode,
			Message:  message,
		},
	)
}

func SetCode(err error, code int) error {
	httpErr := GetHTTPError(err)

	return WrapE(
		err,
		&HTTPError{
			HTTPCode: code,
			Message:  httpErr.Message,
		},
	)
}
