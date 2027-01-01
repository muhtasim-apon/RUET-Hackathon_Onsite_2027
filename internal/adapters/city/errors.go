package city

import (
	"errors"
	"fmt"
	"net/http"
)

// APIError is an answer from the city that is not a success.
type APIError struct {
	Status  int
	Code    string `json:"error"`
	Message string `json:"message"`
	CaseID  string `json:"case_id"` // only with MESSAGE_IN_CASE
}

func (e *APIError) Error() string {
	return fmt.Sprintf("city answered %d %s: %s", e.Status, e.Code, e.Message)
}

// HasCode reports whether err is a city error with this code.
func HasCode(err error, code string) bool {
	apiErr := asAPIError(err)
	return apiErr != nil && apiErr.Code == code
}

func asAPIError(err error) *APIError {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return nil
}

// DidNotHappen reports whether the city said clearly that the request had no
// effect, and that sending it again can help.
func DidNotHappen(err error) bool {
	return HasCode(err, "BANK_UNAVAILABLE") || HasCode(err, "SLOW_DOWN")
}

// OutcomeUnknown reports whether the request may or may not have worked: a bank
// timeout, a broken connection, or any server error we do not recognise.
func OutcomeUnknown(err error) bool {
	if err == nil || DidNotHappen(err) {
		return false
	}
	var apiErr *APIError
	return !errors.As(err, &apiErr) || apiErr.Status >= http.StatusInternalServerError
}

// IsNotFound reports that the city does not know what we asked for.
func IsNotFound(err error) bool {
	apiErr := asAPIError(err)
	return apiErr != nil && apiErr.Status == 404 && apiErr.Code != "RUN_NOT_FOUND"
}
