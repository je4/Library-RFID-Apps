package libraryclient

import (
	"context"

	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient/pkg/event"
)

// Transport defines the minimal underlying broker communication layer required by the library client.
// Any implementation (such as wsbrokerclient.ClientInterface or a lightweight test mock) can be used.
type Transport interface {
	ClientName() string
	Send(ctx context.Context, evt *event.RawEvent) error
	Request(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error)
	RequestN(ctx context.Context, evt *event.RawEvent, num int, rawCh chan *event.RawEvent) error
	Request0(ctx context.Context, evt *event.RawEvent) error
	OnEvent(handler wsbrokerclient.EventHandler) wsbrokerclient.UnsubscribeFunc
	Connect(ctx context.Context) error
	ConnectSync(ctx context.Context) error
	Close() error
}

// Lifecycle defines connection lifecycle and transport access operations.
type Lifecycle interface {
	Connect(ctx context.Context) error
	ConnectSync(ctx context.Context) error
	Close() error
	ClientName() string
	Transport() Transport
	RawClient() Transport
}

// RFIDController defines operations for interacting with RFID reader/writer hardware daemons.
type RFIDController interface {
	// Scoped helper constructor
	RFID(target string) *RFIDHelper

	// Metadata commands
	GetDeviceMetadata(ctx context.Context, target ...string) (*DeviceMetadataResponse, error)
	GetDeviceMetadataForReader(ctx context.Context, target string, readerID string) (*DeviceMetadataResponse, error)
	GetDeviceMetadataMulti(ctx context.Context, target string, expectedResponses int) ([]*DeviceMetadataResponse, error)

	// Tag write commands
	WriteTag(ctx context.Context, target string, req WriteTagRequest) (*WriteTagResponse, error)
	WriteTagForReader(ctx context.Context, target string, readerID string, req WriteTagRequest) (*WriteTagResponse, error)
	WriteTagBatch(ctx context.Context, target string, tags []TagWriteItem) (*WriteTagResponse, error)
	WriteTagBatchStream(ctx context.Context, target string, tags []TagWriteItem, expectedResults int) (<-chan *WriteTagResponse, error)
	WriteTags(ctx context.Context, target string, tags ...TagWriteItem) (*WriteTagResponse, error)
	SendWriteTagBatch(ctx context.Context, target string, tags []TagWriteItem) error
	BroadcastWriteTagBatch(ctx context.Context, channel string, tags []TagWriteItem) error

	// AFI security commands
	WriteAFI(ctx context.Context, target string, req WriteAFIRequest) (*WriteAFIResponse, error)
	WriteAFIForReader(ctx context.Context, target string, readerID string, req WriteAFIRequest) (*WriteAFIResponse, error)
	WriteAFIValue(ctx context.Context, target string, uid string, afi string) (*WriteAFIResponse, error)
	WriteAFIBatch(ctx context.Context, target string, uids []string, afi string) (*WriteAFIResponse, error)
	WriteAFIBatchStream(ctx context.Context, target string, req WriteAFIRequest, expectedResults int) (<-chan *WriteAFIResponse, error)
	SetAFISecured(ctx context.Context, target string, uid ...string) (*WriteAFIResponse, error)
	SetAFIUnsecured(ctx context.Context, target string, uid ...string) (*WriteAFIResponse, error)
	SecureTag(ctx context.Context, target string, uid string) (*WriteAFIResponse, error)
	UnsecureTag(ctx context.Context, target string, uid string) (*WriteAFIResponse, error)
	SendAFI(ctx context.Context, target string, req WriteAFIRequest) error
	BroadcastAFI(ctx context.Context, channel string, req WriteAFIRequest) error

	// Channel subscriptions
	SubscribeTags(ctx context.Context, channel string) (<-chan *TagReadEvent, wsbrokerclient.UnsubscribeFunc, error)
	SubscribeTagsForReader(ctx context.Context, channel string, readerID string) (<-chan *TagReadEvent, wsbrokerclient.UnsubscribeFunc, error)
	SubscribeGateStatus(ctx context.Context, channel string) (<-chan *GateStatusEvent, wsbrokerclient.UnsubscribeFunc, error)
	SubscribeGateStatusForReader(ctx context.Context, channel string, readerID string) (<-chan *GateStatusEvent, wsbrokerclient.UnsubscribeFunc, error)
}

// BarcodeController defines operations for interacting with barcode reader/scanner hardware daemons.
type BarcodeController interface {
	// Scoped helper constructor
	Barcode(target string) *BarcodeHelper

	// Metadata commands
	GetBarcodeDeviceMetadata(ctx context.Context, target ...string) (*BarcodeDeviceMetadataResponse, error)
	GetBarcodeDeviceMetadataForReader(ctx context.Context, target string, readerID string) (*BarcodeDeviceMetadataResponse, error)

	// Channel subscriptions
	SubscribeBarcodes(ctx context.Context, channel string) (<-chan *BarcodeReadEvent, wsbrokerclient.UnsubscribeFunc, error)
	SubscribeBarcodesForReader(ctx context.Context, channel string, readerID string) (<-chan *BarcodeReadEvent, wsbrokerclient.UnsubscribeFunc, error)
}

// EventSubscriber defines event listener registration and event handling methods.
type EventSubscriber interface {
	// RFID Event Handlers
	OnTagRead(handler TagReadHandler) wsbrokerclient.UnsubscribeFunc
	OnTagReadForReader(readerID string, handler TagReadHandler) wsbrokerclient.UnsubscribeFunc
	OnTagsCleared(handler TagsClearedHandler) wsbrokerclient.UnsubscribeFunc
	OnTagsClearedForReader(readerID string, handler TagsClearedHandler) wsbrokerclient.UnsubscribeFunc
	OnDeviceMetadata(handler DeviceMetadataHandler) wsbrokerclient.UnsubscribeFunc
	OnDeviceMetadataForReader(readerID string, handler DeviceMetadataHandler) wsbrokerclient.UnsubscribeFunc
	OnWriteTagResponse(handler WriteTagResponseHandler) wsbrokerclient.UnsubscribeFunc
	OnWriteTagResponseForReader(readerID string, handler WriteTagResponseHandler) wsbrokerclient.UnsubscribeFunc
	OnWriteAFIResponse(handler WriteAFIResponseHandler) wsbrokerclient.UnsubscribeFunc
	OnWriteAFIResponseForReader(readerID string, handler WriteAFIResponseHandler) wsbrokerclient.UnsubscribeFunc
	OnGateStatus(handler GateStatusHandler) wsbrokerclient.UnsubscribeFunc
	OnGateStatusForReader(readerID string, handler GateStatusHandler) wsbrokerclient.UnsubscribeFunc
	OnAnyRFIDEvent(handler AnyRFIDEventHandler) wsbrokerclient.UnsubscribeFunc
	OnAnyRFIDEventForReader(readerID string, handler AnyRFIDEventHandler) wsbrokerclient.UnsubscribeFunc

	// Barcode Event Handlers
	OnBarcodeRead(handler BarcodeReadHandler) wsbrokerclient.UnsubscribeFunc
	OnBarcodeReadForReader(readerID string, handler BarcodeReadHandler) wsbrokerclient.UnsubscribeFunc
	OnBarcodeDeviceMetadata(handler BarcodeDeviceMetadataHandler) wsbrokerclient.UnsubscribeFunc
	OnBarcodeDeviceMetadataForReader(readerID string, handler BarcodeDeviceMetadataHandler) wsbrokerclient.UnsubscribeFunc
	OnAnyBarcodeEvent(handler AnyBarcodeEventHandler) wsbrokerclient.UnsubscribeFunc
	OnAnyBarcodeEventForReader(readerID string, handler AnyBarcodeEventHandler) wsbrokerclient.UnsubscribeFunc

	// Generic & Global Listeners
	OnAnyEvent(handler AnyEventHandler) wsbrokerclient.UnsubscribeFunc
	HandleEvent(evt *wsbrokerclient.RawEvent) (any, error)
}

// Client defines the full library hardware communication interface, composing lifecycle,
// RFID control, barcode control, event subscription, and reader scoping.
type Client interface {
	Lifecycle
	RFIDController
	BarcodeController
	EventSubscriber

	// BrokerClient returns the underlying WSBroker client interface if supported.
	BrokerClient() wsbrokerclient.ClientInterface

	// ForReader returns a reader-scoped client view where commands and event handlers
	// are automatically filtered and targeted to a specific logical reader ID.
	ForReader(readerID string) Client

	// DefaultReaderID returns the configured default reader identifier.
	DefaultReaderID() string
}

// Compile-time checks verifying interface compliance.
var (
	_ Lifecycle         = (*LibraryClient)(nil)
	_ RFIDController    = (*LibraryClient)(nil)
	_ BarcodeController = (*LibraryClient)(nil)
	_ EventSubscriber   = (*LibraryClient)(nil)
	_ Client            = (*LibraryClient)(nil)
)
