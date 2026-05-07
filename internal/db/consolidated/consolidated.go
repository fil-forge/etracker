package consolidated

import (
	"context"
	"errors"
	"time"

	capegress "github.com/fil-forge/go-libstoracha/capabilities/space/egress"
	"github.com/fil-forge/go-ucanto/core/receipt"
	"github.com/fil-forge/go-ucanto/did"
	"github.com/fil-forge/go-ucanto/ucan"
)

type ConsolidatedRecord struct {
	Cause       ucan.Link
	Node        did.DID
	TotalEgress uint64
	Receipt     receipt.AnyReceipt
	ProcessedAt time.Time
}

var ErrNotFound = errors.New("record not found")

type ConsolidatedTable interface {
	Add(ctx context.Context, cause ucan.Link, node did.DID, totalEgress uint64, rcpt capegress.ConsolidateReceipt) error
	Get(ctx context.Context, cause ucan.Link) (*ConsolidatedRecord, error)
	GetStatsByNode(ctx context.Context, node did.DID, since time.Time) ([]ConsolidatedRecord, error)
}
