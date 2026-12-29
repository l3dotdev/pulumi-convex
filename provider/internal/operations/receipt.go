// Package operations implements explicitly triggered, non-reversible receipts.
package operations

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pulumi/pulumi-go-provider/infer"
)

type ExecutionArgs struct {
	ExecutionKey string `pulumi:"executionKey"`
}

func (args ExecutionArgs) Execution() ExecutionArgs { return args }

func (args *ExecutionArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.ExecutionKey, "Required explicit, non-secret execution intent label (1–256 UTF-8 bytes, no control characters). Changing it or any action argument replaces the receipt and intentionally executes again. This is not a server idempotency key or an exactly-once guarantee.")
}

type Keyed interface{ Execution() ExecutionArgs }

type ReceiptOutcome string

const (
	Submitted ReceiptOutcome = "submitted"
	Succeeded ReceiptOutcome = "succeeded"
	Uncertain ReceiptOutcome = "uncertain"
)

func (ReceiptOutcome) Values() []infer.EnumValue[ReceiptOutcome] {
	return []infer.EnumValue[ReceiptOutcome]{{Name: "Submitted", Value: Submitted}, {Name: "Succeeded", Value: Succeeded}, {Name: "Uncertain", Value: Uncertain}}
}

type Receipt struct {
	ReceiptID  string         `pulumi:"receiptId"`
	Operation  string         `pulumi:"operation"`
	Outcome    ReceiptOutcome `pulumi:"outcome"`
	StartedAt  *float64       `pulumi:"startedAt,optional"`
	FinishedAt *float64       `pulumi:"finishedAt,optional"`
}

func (receipt *Receipt) Annotate(a infer.Annotator) {
	a.Describe(&receipt.ReceiptID, "Provider-local random receipt identity, unrelated to input/secret hashes. There is no remote receipt service; import is unsupported.")
	a.Describe(&receipt.Operation, "Fixed operation kind, not a caller-selected URL or method.")
	a.Describe(&receipt.Outcome, "Historical outcome: submitted means API acceptance, not asynchronous convergence; succeeded requires explicit operation-specific confirmation; uncertain requires remote inspection before new execution intent.")
	a.Describe(&receipt.StartedAt, "Local execution start in milliseconds, not a remote transaction timestamp.")
	a.Describe(&receipt.FinishedAt, "Local response/failure processing time. Does not promise remote completion or rollback.")
}

func validateExecutionKey(value string) error {
	if len(value) < 1 || len(value) > 256 || !utf8.ValidString(value) || strings.TrimSpace(value) == "" || strings.ContainsFunc(value, unicode.IsControl) {
		return errors.New("executionKey must be a nonempty non-secret UTF-8 label without control characters, at most 256 bytes")
	}
	return nil
}

func validKind(kind string) bool {
	if len(kind) < 1 || len(kind) > 64 {
		return false
	}
	for _, character := range kind {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
			return false
		}
	}
	return true
}

func newReceiptID(kind string, random io.Reader) (string, error) {
	if random == nil {
		random = rand.Reader
	}
	var nonce [16]byte
	if _, err := io.ReadFull(random, nonce[:]); err != nil {
		return "", errors.New("cannot allocate operation receipt identity; no action was submitted")
	}
	return "v1/operation/" + kind + "/" + hex.EncodeToString(nonce[:]), nil
}

func validateReceiptID(id, kind string) error {
	prefix := "v1/operation/" + kind + "/"
	if !strings.HasPrefix(id, prefix) {
		return errors.New("operation receipt identity does not match its recorded kind")
	}
	nonce := strings.TrimPrefix(id, prefix)
	decoded, err := hex.DecodeString(nonce)
	if err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != nonce {
		return errors.New("invalid provider-local operation receipt identity")
	}
	return nil
}

func validateRecorded(id, kind string, receipt Receipt) error {
	if receipt.ReceiptID == "" {
		return errors.New("operation receipt import is unsupported: no remote receipt can reconstruct execution intent or historical outcome; declare an explicit operation and executionKey instead")
	}
	if err := validateReceiptID(id, kind); err != nil {
		return err
	}
	if receipt.ReceiptID != id || receipt.Operation != kind {
		return errors.New("operation receipt state identity does not match; refusing to fabricate historical execution")
	}
	if receipt.Outcome != Submitted && receipt.Outcome != Succeeded && receipt.Outcome != Uncertain {
		return errors.New("operation receipt has no supported historical outcome")
	}
	return nil
}
