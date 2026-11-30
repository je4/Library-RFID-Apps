package libraryclient

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient/pkg/event"
)

func TestLibraryClient_FluentRFIDHelper(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Configure fake response for metadata
	fakeBroker.requestFunc = func(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error) {
		switch evt.Type {
		case EventGetDeviceMetadata:
			return wsbrokerclient.NewRawEvent(EventDeviceMetadataResponse, "rfid-daemon", "test-client", DeviceMetadataResponseData{
				ReaderID:   "pad-01",
				DeviceType: "FEIG PRH101",
				Status:     "ok",
			})
		case EventWriteTag:
			return wsbrokerclient.NewRawEvent(EventWriteTagResponse, "rfid-daemon", "test-client", WriteTagResponseData{
				Status:   "ok",
				ReaderID: "pad-01",
				UID:      "E004010000000001",
				ItemID:   "BOOK-9999",
			})
		case EventWriteAFI:
			return wsbrokerclient.NewRawEvent(EventWriteAFIResponse, "rfid-daemon", "test-client", WriteAFIResponseData{
				Status:   "ok",
				ReaderID: "pad-01",
				UID:      "E004010000000001",
				AFI:      "07",
			})
		default:
			return nil, nil
		}
	}

	rfid := client.RFID("rfid-daemon").ForReader("pad-01")
	assert.Equal(t, "rfid-daemon", rfid.Target())
	assert.Equal(t, "pad-01", rfid.ReaderID())

	// 1. GetMetadata
	meta, err := rfid.GetMetadata(ctx)
	require.NoError(t, err)
	assert.Equal(t, "FEIG PRH101", meta.Data.DeviceType)

	// 2. Write single tag
	writeResp, err := rfid.Write(ctx, "E004010000000001", "BOOK-9999", "CH-000001-1", AFISecured)
	require.NoError(t, err)
	assert.True(t, writeResp.Data.IsSuccess())
	assert.Equal(t, "BOOK-9999", writeResp.Data.ItemID)

	// 3. Write batch
	writeBatchResp, err := rfid.WriteBatch(ctx, TagWriteItem{
		UID:    "E004010000000001",
		ItemID: "BOOK-9999",
		ISIL:   "CH-000001-1",
		AFI:    AFISecured,
	})
	require.NoError(t, err)
	assert.True(t, writeBatchResp.Data.IsSuccess())

	// 4. SecureTag & SetSecured
	secResp, err := rfid.SecureTag(ctx, "E004010000000001")
	require.NoError(t, err)
	assert.True(t, secResp.Data.IsSuccess())
	assert.True(t, secResp.Data.IsSecured())

	// 5. UnsecureTag & SetUnsecured
	fakeBroker.requestFunc = func(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error) {
		return wsbrokerclient.NewRawEvent(EventWriteAFIResponse, "rfid-daemon", "test-client", WriteAFIResponseData{
			Status:   "ok",
			ReaderID: "pad-01",
			UID:      "E004010000000001",
			AFI:      "C2",
		})
	}
	unsecResp, err := rfid.UnsecureTag(ctx, "E004010000000001")
	require.NoError(t, err)
	assert.True(t, unsecResp.Data.IsSuccess())
	assert.True(t, unsecResp.Data.IsUnsecured())

	// 6. WriteAFIValue
	fakeBroker.requestFunc = func(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error) {
		return wsbrokerclient.NewRawEvent(EventWriteAFIResponse, "rfid-daemon", "test-client", WriteAFIResponseData{
			Status:   "ok",
			ReaderID: "pad-01",
			UID:      "E004010000000001",
			AFI:      "07",
		})
	}
	afiValResp, err := rfid.WriteAFIValue(ctx, "E004010000000001", "07")
	require.NoError(t, err)
	assert.NotNil(t, afiValResp)
}

func TestLibraryClient_FluentBarcodeHelper(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	fakeBroker.requestFunc = func(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error) {
		if evt.Type == EventBarcodeGetDeviceMetadata {
			return wsbrokerclient.NewRawEvent(EventBarcodeDeviceMetadataResponse, "barcode-daemon", "test-client", BarcodeDeviceMetadataResponseData{
				ReaderID:   "scanner-01",
				DeviceType: "Honeywell Xenon 1900",
				Port:       "COM3",
				Status:     "ok",
			})
		}
		return nil, nil
	}

	barcode := client.Barcode("barcode-daemon").ForReader("scanner-01")
	assert.Equal(t, "barcode-daemon", barcode.Target())
	assert.Equal(t, "scanner-01", barcode.ReaderID())

	meta, err := barcode.GetMetadata(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Honeywell Xenon 1900", meta.Data.DeviceType)
	assert.Equal(t, "COM3", meta.Data.Port)
}

// minimalCustomTransport demonstrates using a custom Transport implementation without wsbrokerclient.
type minimalCustomTransport struct {
	clientName string
	events     []func(rawEvt *event.RawEvent)
	lastSent   *event.RawEvent
}

func (m *minimalCustomTransport) ClientName() string { return m.clientName }
func (m *minimalCustomTransport) Send(ctx context.Context, evt *event.RawEvent) error {
	m.lastSent = evt
	return nil
}
func (m *minimalCustomTransport) Request(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error) {
	m.lastSent = evt
	return wsbrokerclient.NewRawEvent(EventWriteTagResponse, "daemon", m.clientName, WriteTagResponseData{
		Status: "ok",
		UID:    "E001",
	})
}
func (m *minimalCustomTransport) RequestN(ctx context.Context, evt *event.RawEvent, num int, rawCh chan *event.RawEvent) error {
	defer close(rawCh)
	return nil
}
func (m *minimalCustomTransport) Request0(ctx context.Context, evt *event.RawEvent) error {
	m.lastSent = evt
	return nil
}
func (m *minimalCustomTransport) OnEvent(handler wsbrokerclient.EventHandler) wsbrokerclient.UnsubscribeFunc {
	m.events = append(m.events, handler)
	return func() {}
}
func (m *minimalCustomTransport) Connect(ctx context.Context) error     { return nil }
func (m *minimalCustomTransport) ConnectSync(ctx context.Context) error { return nil }
func (m *minimalCustomTransport) Close() error                          { return nil }

func TestLibraryClient_CustomTransportDecoupling(t *testing.T) {
	customTransport := &minimalCustomTransport{clientName: "custom-app"}
	client, err := New(customTransport)
	require.NoError(t, err)

	assert.Equal(t, "custom-app", client.ClientName())
	assert.Equal(t, customTransport, client.Transport())
	assert.Equal(t, customTransport, client.RawClient())

	ctx := context.Background()
	resp, err := client.RFID("daemon").Write(ctx, "E001", "ITEM-1", "ISIL", AFISecured)
	require.NoError(t, err)
	assert.True(t, resp.Data.IsSuccess())
	assert.Equal(t, "E001", resp.Data.UID)
}
