package libraryclient

import (
	"context"
	"strings"

	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
)

// RFIDHelper provides a fluent, ergonomic API for executing RFID operations scoped to a target and optional reader ID.
type RFIDHelper struct {
	client   RFIDController
	target   string
	readerID string
}

// NewRFIDHelper creates an RFIDHelper bound to a target and optional readerID.
func NewRFIDHelper(client RFIDController, target string, readerID ...string) *RFIDHelper {
	rID := ""
	if len(readerID) > 0 {
		rID = strings.TrimSpace(readerID[0])
	}
	return &RFIDHelper{
		client:   client,
		target:   strings.TrimSpace(target),
		readerID: rID,
	}
}

// Target returns the target hardware daemon identifier.
func (h *RFIDHelper) Target() string {
	return h.target
}

// ReaderID returns the scoped reader identifier.
func (h *RFIDHelper) ReaderID() string {
	return h.readerID
}

// ForReader returns a new RFIDHelper scoped to the given reader ID.
func (h *RFIDHelper) ForReader(readerID string) *RFIDHelper {
	return &RFIDHelper{
		client:   h.client,
		target:   h.target,
		readerID: strings.TrimSpace(readerID),
	}
}

// GetMetadata queries hardware and firmware diagnostic details.
func (h *RFIDHelper) GetMetadata(ctx context.Context) (*DeviceMetadataResponse, error) {
	if h.readerID != "" {
		return h.client.GetDeviceMetadataForReader(ctx, h.target, h.readerID)
	}
	return h.client.GetDeviceMetadata(ctx, h.target)
}

// WriteTag writes transponder data.
func (h *RFIDHelper) WriteTag(ctx context.Context, req WriteTagRequest) (*WriteTagResponse, error) {
	if h.readerID != "" && req.ReaderID == "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteTag(ctx, h.target, req)
}

// Write writes a single transponder with the given metadata.
func (h *RFIDHelper) Write(ctx context.Context, uid, itemID, isil, afi string) (*WriteTagResponse, error) {
	req := NewWriteTagRequest(uid, itemID, isil, afi)
	if h.readerID != "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteTag(ctx, h.target, req)
}

// WriteBatch writes multiple transponders synchronously in batch mode.
func (h *RFIDHelper) WriteBatch(ctx context.Context, tags ...TagWriteItem) (*WriteTagResponse, error) {
	req := NewWriteTagBatchRequest(tags)
	if h.readerID != "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteTag(ctx, h.target, req)
}

// WriteBatchStream writes multiple transponders and streams results over a channel.
func (h *RFIDHelper) WriteBatchStream(ctx context.Context, tags []TagWriteItem, expectedResults int) (<-chan *WriteTagResponse, error) {
	if h.readerID != "" {
		if c, ok := h.client.(*LibraryClient); ok {
			return c.writeTagBatchStreamWithReader(ctx, h.target, tags, h.readerID, expectedResults)
		}
	}
	return h.client.WriteTagBatchStream(ctx, h.target, tags, expectedResults)
}

// SendWriteBatch sends an asynchronous batch write command.
func (h *RFIDHelper) SendWriteBatch(ctx context.Context, tags ...TagWriteItem) error {
	if h.readerID != "" {
		if c, ok := h.client.(*LibraryClient); ok {
			return c.sendWriteTagBatchWithReader(ctx, h.target, tags, h.readerID)
		}
	}
	return h.client.SendWriteTagBatch(ctx, h.target, tags)
}

// WriteAFI writes AFI security byte data.
func (h *RFIDHelper) WriteAFI(ctx context.Context, req WriteAFIRequest) (*WriteAFIResponse, error) {
	if h.readerID != "" && req.ReaderID == "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteAFI(ctx, h.target, req)
}

// WriteAFIValue writes an explicit AFI byte to a specific transponder UID.
func (h *RFIDHelper) WriteAFIValue(ctx context.Context, uid, afi string) (*WriteAFIResponse, error) {
	req := NewWriteAFIRequest(uid, afi)
	if h.readerID != "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteAFI(ctx, h.target, req)
}

// WriteAFIBatch writes an AFI byte to multiple transponders.
func (h *RFIDHelper) WriteAFIBatch(ctx context.Context, uids []string, afi string) (*WriteAFIResponse, error) {
	req := NewWriteAFIBatchRequest(afi, uids)
	if h.readerID != "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteAFI(ctx, h.target, req)
}

// WriteAFIBatchStream streams AFI batch write results.
func (h *RFIDHelper) WriteAFIBatchStream(ctx context.Context, req WriteAFIRequest, expectedResults int) (<-chan *WriteAFIResponse, error) {
	if h.readerID != "" && req.ReaderID == "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteAFIBatchStream(ctx, h.target, req, expectedResults)
}

// SetSecured sets the AFI status of transponders to secured (AFISecured = "07").
func (h *RFIDHelper) SetSecured(ctx context.Context, uids ...string) (*WriteAFIResponse, error) {
	req := NewWriteAFIBatchRequest(AFISecured, uids)
	if h.readerID != "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteAFI(ctx, h.target, req)
}

// SetUnsecured sets the AFI status of transponders to unsecured (AFIUnsecured = "C2").
func (h *RFIDHelper) SetUnsecured(ctx context.Context, uids ...string) (*WriteAFIResponse, error) {
	req := NewWriteAFIBatchRequest(AFIUnsecured, uids)
	if h.readerID != "" {
		req.ReaderID = h.readerID
	}
	return h.client.WriteAFI(ctx, h.target, req)
}

// SecureTag sets the AFI security status of a single transponder to secured (AFISecured = "07").
func (h *RFIDHelper) SecureTag(ctx context.Context, uid string) (*WriteAFIResponse, error) {
	return h.SetSecured(ctx, uid)
}

// UnsecureTag sets the AFI security status of a single transponder to unsecured (AFIUnsecured = "C2").
func (h *RFIDHelper) UnsecureTag(ctx context.Context, uid string) (*WriteAFIResponse, error) {
	return h.SetUnsecured(ctx, uid)
}

// SendAFI sends an asynchronous AFI command.
func (h *RFIDHelper) SendAFI(ctx context.Context, req WriteAFIRequest) error {
	if h.readerID != "" && req.ReaderID == "" {
		req.ReaderID = h.readerID
	}
	return h.client.SendAFI(ctx, h.target, req)
}

// SubscribeTags subscribes to live tag read events on a channel.
func (h *RFIDHelper) SubscribeTags(ctx context.Context, channel string) (<-chan *TagReadEvent, wsbrokerclient.UnsubscribeFunc, error) {
	if h.readerID != "" {
		return h.client.SubscribeTagsForReader(ctx, channel, h.readerID)
	}
	return h.client.SubscribeTags(ctx, channel)
}

// SubscribeGateStatus subscribes to live gate status events on a channel.
func (h *RFIDHelper) SubscribeGateStatus(ctx context.Context, channel string) (<-chan *GateStatusEvent, wsbrokerclient.UnsubscribeFunc, error) {
	if h.readerID != "" {
		return h.client.SubscribeGateStatusForReader(ctx, channel, h.readerID)
	}
	return h.client.SubscribeGateStatus(ctx, channel)
}
