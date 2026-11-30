package libraryclient

import (
	"context"
	"strings"

	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
)

// BarcodeHelper provides a fluent, ergonomic API for executing barcode scanner operations scoped to a target and optional reader ID.
type BarcodeHelper struct {
	client   BarcodeController
	target   string
	readerID string
}

// NewBarcodeHelper creates a BarcodeHelper bound to a target and optional readerID.
func NewBarcodeHelper(client BarcodeController, target string, readerID ...string) *BarcodeHelper {
	rID := ""
	if len(readerID) > 0 {
		rID = strings.TrimSpace(readerID[0])
	}
	return &BarcodeHelper{
		client:   client,
		target:   strings.TrimSpace(target),
		readerID: rID,
	}
}

// Target returns the target hardware daemon identifier.
func (h *BarcodeHelper) Target() string {
	return h.target
}

// ReaderID returns the scoped reader identifier.
func (h *BarcodeHelper) ReaderID() string {
	return h.readerID
}

// ForReader returns a new BarcodeHelper scoped to the given reader ID.
func (h *BarcodeHelper) ForReader(readerID string) *BarcodeHelper {
	return &BarcodeHelper{
		client:   h.client,
		target:   h.target,
		readerID: strings.TrimSpace(readerID),
	}
}

// GetMetadata queries barcode scanner hardware and diagnostic startup report.
func (h *BarcodeHelper) GetMetadata(ctx context.Context) (*BarcodeDeviceMetadataResponse, error) {
	if h.readerID != "" {
		return h.client.GetBarcodeDeviceMetadataForReader(ctx, h.target, h.readerID)
	}
	return h.client.GetBarcodeDeviceMetadata(ctx, h.target)
}

// Subscribe subscribes to live barcode read events on a channel.
func (h *BarcodeHelper) Subscribe(ctx context.Context, channel string) (<-chan *BarcodeReadEvent, wsbrokerclient.UnsubscribeFunc, error) {
	if h.readerID != "" {
		return h.client.SubscribeBarcodesForReader(ctx, channel, h.readerID)
	}
	return h.client.SubscribeBarcodes(ctx, channel)
}
