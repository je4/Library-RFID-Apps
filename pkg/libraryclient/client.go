package libraryclient

import (
	"context"
	"strings"
	"sync"

	"emperror.dev/errors"
	"github.com/je4/utils/v2/pkg/zLogger"
	"github.com/rs/zerolog"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient/pkg/event"
)

// AnyEventHandler receives any parsed RFID or Barcode event payload.
type AnyEventHandler func(evt any)

// LibraryClient implements the Client interface for library RFID and barcode operations over a minimal Transport.
type LibraryClient struct {
	transport Transport
	config    *clientConfig
	logger    zLogger.ZLogger

	// RFID handlers
	tagReadHandlers    HandlerRegistry[TagReadHandler]
	clearedHandlers    HandlerRegistry[TagsClearedHandler]
	rfidMetaHandlers   HandlerRegistry[DeviceMetadataHandler]
	writeTagHandlers   HandlerRegistry[WriteTagResponseHandler]
	writeAFIHandlers   HandlerRegistry[WriteAFIResponseHandler]
	gateStatusHandlers HandlerRegistry[GateStatusHandler]
	anyRFIDHandlers    HandlerRegistry[AnyRFIDEventHandler]

	// Barcode handlers
	barcodeReadHandlers HandlerRegistry[BarcodeReadHandler]
	barcodeMetaHandlers HandlerRegistry[BarcodeDeviceMetadataHandler]
	anyBarcodeHandlers  HandlerRegistry[AnyBarcodeEventHandler]

	// Global handlers
	anyHandlers HandlerRegistry[AnyEventHandler]

	brokerUnsub wsbrokerclient.UnsubscribeFunc
	closeOnce   sync.Once
}

// New creates a new LibraryClient on top of an existing Transport implementation.
func New(transport Transport, opts ...Option) (*LibraryClient, error) {
	if transport == nil {
		return nil, errors.New("transport cannot be nil")
	}

	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}

	logger := cfg.logger
	if logger == nil {
		nop := zerolog.Nop()
		logger = &nop
		cfg.logger = logger
	}

	c := &LibraryClient{
		transport: transport,
		config:    cfg,
		logger:    logger,
	}

	// Register listener for incoming events from the transport
	unsub := transport.OnEvent(func(rawEvt *event.RawEvent) {
		if _, err := c.HandleEvent(rawEvt); err != nil && c.logger != nil {
			c.logger.Error().Err(err).Msg("failed to handle incoming event")
		}
	})
	c.brokerUnsub = unsub

	return c, nil
}

// NewFromConfig initializes a new WSBroker client internally and wraps it with LibraryClient.
func NewFromConfig(brokerCfg wsbrokerclient.Config, opts ...Option) (*LibraryClient, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}

	if cfg.clientName != "" && brokerCfg.ClientName == "" {
		brokerCfg.ClientName = cfg.clientName
	}

	if len(cfg.channels) > 0 {
		for _, ch := range cfg.channels {
			if !strings.EqualFold(ch, "all") && !containsString(brokerCfg.InitialChannels, ch) {
				brokerCfg.InitialChannels = append(brokerCfg.InitialChannels, ch)
			}
		}
	}

	brokerClient, err := wsbrokerclient.New(brokerCfg)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create wsbroker client")
	}

	return New(brokerClient, opts...)
}

func containsString(slice []string, val string) bool {
	for _, s := range slice {
		if strings.EqualFold(s, val) {
			return true
		}
	}
	return false
}

// Transport returns the underlying Transport instance.
func (c *LibraryClient) Transport() Transport {
	return c.transport
}

// RawClient returns the underlying Transport instance (alias for Transport).
func (c *LibraryClient) RawClient() Transport {
	return c.transport
}

// ClientName returns the client identifier name.
func (c *LibraryClient) ClientName() string {
	return c.transport.ClientName()
}

// BrokerClient returns the underlying WSBroker client interface if supported.
func (c *LibraryClient) BrokerClient() wsbrokerclient.ClientInterface {
	if bc, ok := c.transport.(wsbrokerclient.ClientInterface); ok {
		return bc
	}
	return nil
}

// Connect initiates asynchronous connection to the WSBroker server.
func (c *LibraryClient) Connect(ctx context.Context) error {
	return c.transport.Connect(ctx)
}

// ConnectSync connects synchronously and blocks until connected or ctx expires.
func (c *LibraryClient) ConnectSync(ctx context.Context) error {
	return c.transport.ConnectSync(ctx)
}

// Close gracefully shuts down the client and releases connections.
func (c *LibraryClient) Close() error {
	var err error
	c.closeOnce.Do(func() {
		if c.brokerUnsub != nil {
			c.brokerUnsub()
		}
		err = c.transport.Close()
	})
	return err
}

// RFID returns a fluent RFIDHelper bound to a specific target daemon.
func (c *LibraryClient) RFID(target string) *RFIDHelper {
	return NewRFIDHelper(c, target, c.config.defaultReaderID)
}

// Barcode returns a fluent BarcodeHelper bound to a specific target daemon.
func (c *LibraryClient) Barcode(target string) *BarcodeHelper {
	return NewBarcodeHelper(c, target, c.config.defaultReaderID)
}

// ForReader returns a reader-scoped client view where commands and event handlers
// are automatically filtered and targeted to a specific logical reader ID.
func (c *LibraryClient) ForReader(readerID string) Client {
	return &readerScopedClient{
		parent:   c,
		readerID: strings.TrimSpace(readerID),
	}
}

// DefaultReaderID returns the configured default reader identifier.
func (c *LibraryClient) DefaultReaderID() string {
	return c.config.defaultReaderID
}

func (c *LibraryClient) resolveTarget(target ...string) (string, error) {
	if len(target) > 0 && strings.TrimSpace(target[0]) != "" {
		return strings.TrimSpace(target[0]), nil
	}
	if c.config.defaultTarget != "" {
		return c.config.defaultTarget, nil
	}
	return "", errors.New("target reader client name or channel is required (no default configured)")
}
