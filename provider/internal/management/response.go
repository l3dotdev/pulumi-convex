package management

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

const (
	MaxErrorBytes   = 64 << 10
	MaxSuccessBytes = 8 << 20
)

type FailureKind string

const (
	Authentication FailureKind = "authentication"
	Authorization  FailureKind = "authorization"
	Missing        FailureKind = "missing"
	Validation     FailureKind = "validation"
	Entitlement    FailureKind = "entitlement"
	Throttled      FailureKind = "throttled"
	Transient      FailureKind = "transient"
	Contract       FailureKind = "response-contract"
	Transport      FailureKind = "transport"
	Canceled       FailureKind = "canceled"
)

// Failure contains only bounded, reviewed diagnostic fields. Raw request URLs,
// bodies, response messages, and transport errors are never retained.
type Failure struct {
	Operation string
	Status    int
	Kind      FailureKind
	Code      string
	Uncertain bool
	cause     error
}

func (f *Failure) Error() string {
	message := fmt.Sprintf("convex %s: %s", f.Operation, f.Kind)
	if f.Status != 0 {
		message += fmt.Sprintf(" (HTTP %d)", f.Status)
	}
	if f.Code != "" {
		message += " [" + f.Code + "]"
	}
	if f.Uncertain {
		message += "; remote outcome is uncertain; inspect remote state before explicitly retrying"
	}
	return message
}

func (f *Failure) Unwrap() error { return f.cause }

// Decode closes the response and decodes only the operation's declared success
// status/body. Use struct{} for operations without a declared response body.
func Decode[T any](key string, response *http.Response, requestErr error) (T, error) {
	var zero T
	if response != nil && response.Body != nil {
		defer func() { _ = response.Body.Close() }()
	}
	operation, err := lookupOperation(key)
	if err != nil {
		return zero, err
	}
	failure := &Failure{Operation: operation.Name, Kind: Transport}
	mutation := operation.Method != http.MethodGet && operation.Method != http.MethodHead
	if requestErr != nil {
		var unsent *notDispatched
		failure.Uncertain = mutation && !errors.As(requestErr, &unsent)
		if errors.Is(requestErr, context.Canceled) {
			failure.Kind, failure.cause = Canceled, context.Canceled
		} else if errors.Is(requestErr, context.DeadlineExceeded) {
			failure.Kind, failure.cause = Canceled, context.DeadlineExceeded
		}
		return zero, failure
	}
	if response == nil {
		failure.Uncertain = mutation
		return zero, failure
	}
	failure.Status = response.StatusCode
	success, declared := operation.Success[response.StatusCode]
	if !declared {
		failure.Kind = statusKind(response.StatusCode)
		failure.Uncertain = mutation && (response.StatusCode >= 500 || response.StatusCode < 400)
		if response.Body != nil {
			body, _ := io.ReadAll(io.LimitReader(response.Body, MaxErrorBytes))
			failure.Code = safeErrorCode(body)
			if failure.Code == "EntitlementRequired" {
				failure.Kind = Entitlement
			}
		}
		return zero, failure
	}
	failure.Kind, failure.Uncertain = Contract, mutation
	if response.Body == nil {
		if !success.JSON {
			return zero, nil
		}
		return zero, failure
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxSuccessBytes+1))
	if err != nil || len(body) > MaxSuccessBytes {
		return zero, failure
	}
	if !success.JSON {
		return zero, nil
	}
	contentType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || (contentType != "application/json" && !strings.HasSuffix(contentType, "+json")) ||
		len(bytes.TrimSpace(body)) == 0 || bytes.Equal(bytes.TrimSpace(body), []byte("null")) ||
		!validBody(body, success.Schema) {
		return zero, failure
	}
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		return zero, failure
	}
	return value, nil
}

func statusKind(status int) FailureKind {
	switch status {
	case 401:
		return Authentication
	case 403:
		return Authorization
	case 404, 410:
		return Missing
	case 400, 409, 422:
		return Validation
	case 402:
		return Entitlement
	case 429:
		return Throttled
	default:
		if status >= 500 && status <= 599 {
			return Transient
		}
		return Contract
	}
}

func safeErrorCode(body []byte) string {
	var envelope struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return ""
	}
	// A character/length check is insufficient: tokens can also be short
	// alphanumeric strings. Only reviewed codes can reach diagnostics.
	switch envelope.Code {
	case "Unauthorized", "Unauthenticated", "Forbidden", "NotFound",
		"BadRequest", "RateLimited", "InternalServerError", "ProjectNotFound",
		"DeploymentNotFound", "EntitlementRequired", "CustomRoleInUse":
		return envelope.Code
	default:
		return ""
	}
}
