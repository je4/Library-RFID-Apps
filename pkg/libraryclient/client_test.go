package libraryclient

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
)

func TestLibraryClient_Initialization(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker,
		WithDefaultTarget("rfid-daemon"),
		WithDefaultReaderID("pad-01"),
		WithDefaultTimeout(10*time.Second),
		WithChannels("all", "rfid"),
	)
	require.NoError(t, err)
	require.NotNil(t, client)

	assert.Equal(t, fakeBroker, client.BrokerClient())
	assert.Equal(t, "pad-01", client.DefaultReaderID())

	err = client.Connect(context.Background())
	assert.NoError(t, err)

	err = client.Close()
	assert.NoError(t, err)
}

func TestLibraryClient_RFIDEventDispatch(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	var tagReadReceived *TagReadEvent
	var tagsClearedReceived *TagsClearedEvent
	var rfidMetaReceived *DeviceMetadataResponse
	var writeTagReceived *WriteTagResponse
	var writeAFIReceived *WriteAFIResponse
	var anyRFIDReceived []any
	var anyEventReceived []any

	client.OnTagRead(func(evt *TagReadEvent) {
		tagReadReceived = evt
	})
	client.OnTagsCleared(func(evt *TagsClearedEvent) {
		tagsClearedReceived = evt
	})
	client.OnDeviceMetadata(func(evt *DeviceMetadataResponse) {
		rfidMetaReceived = evt
	})
	client.OnWriteTagResponse(func(evt *WriteTagResponse) {
		writeTagReceived = evt
	})
	client.OnWriteAFIResponse(func(evt *WriteAFIResponse) {
		writeAFIReceived = evt
	})
	client.OnAnyRFIDEvent(func(evt any) {
		anyRFIDReceived = append(anyRFIDReceived, evt)
	})
	client.OnAnyEvent(func(evt any) {
		anyEventReceived = append(anyEventReceived, evt)
	})

	// 1. Emit TagReadEvent
	rawTagEvt, err := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", TagReadData{
		UID:      "E004010000000001",
		ItemID:   "BOOK-12345",
		ReaderID: "pad-01",
		AFI:      "07",
		CRCOk:    true,
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawTagEvt)

	require.NotNil(t, tagReadReceived)
	assert.Equal(t, "BOOK-12345", tagReadReceived.Data.ItemID)
	assert.Equal(t, "E004010000000001", tagReadReceived.Data.UID)
	assert.True(t, tagReadReceived.Data.IsSecured())

	// 2. Emit TagsClearedEvent
	rawClearedEvt, err := wsbrokerclient.NewRawEvent(EventTagsCleared, "rfid-daemon", "test-client", TagsClearedData{
		ReaderID: "pad-01",
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawClearedEvt)

	require.NotNil(t, tagsClearedReceived)
	assert.Equal(t, "pad-01", tagsClearedReceived.Data.ReaderID)

	// 3. Emit WriteTagResponse
	rawWriteTagEvt, err := wsbrokerclient.NewRawEvent(EventWriteTagResponse, "rfid-daemon", "test-client", WriteTagResponseData{
		Status: "ok",
		UID:    "E004010000000001",
		ItemID: "BOOK-12345",
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawWriteTagEvt)

	require.NotNil(t, writeTagReceived)
	assert.True(t, writeTagReceived.Data.IsSuccess())

	// 4. Emit WriteAFIResponse
	rawWriteAFIEvt, err := wsbrokerclient.NewRawEvent(EventWriteAFIResponse, "rfid-daemon", "test-client", WriteAFIResponseData{
		Status: "ok",
		AFI:    "C2",
		UID:    "E004010000000001",
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawWriteAFIEvt)

	require.NotNil(t, writeAFIReceived)
	assert.True(t, writeAFIReceived.Data.IsUnsecured())

	// 5. Emit DeviceMetadataResponse
	rawMetaEvt, err := wsbrokerclient.NewRawEvent(EventDeviceMetadataResponse, "rfid-daemon", "test-client", DeviceMetadataResponseData{
		Status:   "ok",
		DeviceID: "feig-lr2500",
		ReaderID: "pad-01",
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawMetaEvt)

	require.NotNil(t, rfidMetaReceived)
	assert.Equal(t, "feig-lr2500", rfidMetaReceived.Data.DeviceID)

	// Verify any listeners received all 5 RFID events
	assert.Len(t, anyRFIDReceived, 5)
	assert.Len(t, anyEventReceived, 5)
}

func TestLibraryClient_TagReadTimeDispatch(t *testing.T) {
	client, err := New(newFakeBroker("test-client"))
	require.NoError(t, err)

	var received *TagReadEvent
	client.OnTagRead(func(evt *TagReadEvent) { received = evt })
	raw, err := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", map[string]any{
		"uid": "E001", "time": "2026-11-12T09:59:00Z",
	})
	require.NoError(t, err)
	_, err = client.HandleEvent(raw)
	require.NoError(t, err)
	require.NotNil(t, received)
	require.NotNil(t, received.Data.Time)
	want, err := time.Parse(time.RFC3339, "2026-11-12T09:59:00Z")
	require.NoError(t, err)
	assert.True(t, received.Data.Time.Equal(want))
}

func TestLibraryClient_TagReadOptionalTimeDispatch(t *testing.T) {
	tests := []struct {
		name     string
		payload  map[string]any
		wantTime string
		wantErr  bool
	}{
		{
			name:     "valid time",
			payload:  map[string]any{"uid": "E001", "time": "2026-11-12T09:59:00Z"},
			wantTime: "2026-11-12T09:59:00Z",
		},
		{
			name:    "missing time",
			payload: map[string]any{"uid": "E001"},
		},
		{
			name:    "empty time",
			payload: map[string]any{"uid": "E001", "time": ""},
		},
		{
			name:    "invalid time",
			payload: map[string]any{"uid": "E001", "time": "not-a-time"},
		},
		{
			name:    "invalid payload field",
			payload: map[string]any{"uid": 123, "time": "not-a-time"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := New(newFakeBroker("test-client"))
			require.NoError(t, err)

			var received *TagReadEvent
			client.OnTagRead(func(evt *TagReadEvent) { received = evt })
			raw, err := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", tt.payload)
			require.NoError(t, err)

			_, err = client.HandleEvent(raw)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, received)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, received)
			if tt.wantTime == "" {
				assert.Nil(t, received.Data.Time)
				return
			}

			require.NotNil(t, received.Data.Time)
			want, err := time.Parse(time.RFC3339, tt.wantTime)
			require.NoError(t, err)
			assert.True(t, received.Data.Time.Equal(want))
		})
	}
}

func TestLibraryClient_BarcodeEventDispatch(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	var barcodeReadReceived *BarcodeReadEvent
	var barcodeMetaReceived *BarcodeDeviceMetadataResponse
	var anyBarcodeReceived []any
	var anyEventReceived []any

	client.OnBarcodeRead(func(evt *BarcodeReadEvent) {
		barcodeReadReceived = evt
	})
	client.OnBarcodeDeviceMetadata(func(evt *BarcodeDeviceMetadataResponse) {
		barcodeMetaReceived = evt
	})
	client.OnAnyBarcodeEvent(func(evt any) {
		anyBarcodeReceived = append(anyBarcodeReceived, evt)
	})
	client.OnAnyEvent(func(evt any) {
		anyEventReceived = append(anyEventReceived, evt)
	})

	// 1. Emit BarcodeReadEvent
	rawBCEvt, err := wsbrokerclient.NewRawEvent(EventBarcodeRead, "barcode-daemon", "test-client", BarcodeReadData{
		Barcode:   "9783161484100",
		ItemID:    "9783161484100",
		ReaderID:  "scanner-01",
		Symbology: "EAN-13",
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawBCEvt)

	require.NotNil(t, barcodeReadReceived)
	assert.Equal(t, "9783161484100", barcodeReadReceived.Data.Barcode)
	assert.Equal(t, "scanner-01", barcodeReadReceived.Data.ReaderID)

	// 2. Emit Barcode Device Metadata
	rawBCMetaEvt, err := wsbrokerclient.NewRawEvent(EventBarcodeDeviceMetadataResponse, "barcode-daemon", "test-client", BarcodeDeviceMetadataResponseData{
		Status:   "ok",
		DeviceID: "honeywell-1300g",
		Port:     "COM3",
	})
	require.NoError(t, err)
	fakeBroker.emitIncomingEvent(rawBCMetaEvt)

	require.NotNil(t, barcodeMetaReceived)
	assert.Equal(t, "honeywell-1300g", barcodeMetaReceived.Data.DeviceID)

	assert.Len(t, anyBarcodeReceived, 2)
	assert.Len(t, anyEventReceived, 2)
}

func TestLibraryClient_ScopedReader(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	scoped := client.ForReader("pad-01")
	assert.Equal(t, "pad-01", scoped.DefaultReaderID())

	var scopedTagCount int
	var scopedBarcodeCount int

	scoped.OnTagRead(func(evt *TagReadEvent) {
		scopedTagCount++
	})
	scoped.OnBarcodeRead(func(evt *BarcodeReadEvent) {
		scopedBarcodeCount++
	})

	// Emit matching reader ID tag
	matchingTag, _ := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", TagReadData{
		ReaderID: "pad-01",
		UID:      "E001",
		ItemID:   "ITEM1",
	})
	fakeBroker.emitIncomingEvent(matchingTag)

	// Emit non-matching reader ID tag
	otherTag, _ := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", TagReadData{
		ReaderID: "pad-02",
		UID:      "E002",
		ItemID:   "ITEM2",
	})
	fakeBroker.emitIncomingEvent(otherTag)

	// Emit matching barcode
	matchingBC, _ := wsbrokerclient.NewRawEvent(EventBarcodeRead, "barcode-daemon", "test-client", BarcodeReadData{
		ReaderID: "pad-01",
		Barcode:  "111111",
	})
	fakeBroker.emitIncomingEvent(matchingBC)

	// Emit non-matching barcode
	otherBC, _ := wsbrokerclient.NewRawEvent(EventBarcodeRead, "barcode-daemon", "test-client", BarcodeReadData{
		ReaderID: "scanner-02",
		Barcode:  "222222",
	})
	fakeBroker.emitIncomingEvent(otherBC)

	assert.Equal(t, 1, scopedTagCount)
	assert.Equal(t, 1, scopedBarcodeCount)
}

func TestLibraryClient_Commands(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	fakeBroker.requestFunc = func(ctx context.Context, evt *wsbrokerclient.RawEvent) (*wsbrokerclient.RawEvent, error) {
		switch evt.Type {
		case EventWriteTag:
			return wsbrokerclient.NewRawEvent(EventWriteTagResponse, "rfid-daemon", "test-client", WriteTagResponseData{
				Status: "ok",
				UID:    "E001",
				ItemID: "ITEM-1",
			})
		case EventWriteAFI:
			return wsbrokerclient.NewRawEvent(EventWriteAFIResponse, "rfid-daemon", "test-client", WriteAFIResponseData{
				Status: "ok",
				AFI:    "07",
				UID:    "E001",
			})
		case EventGetDeviceMetadata:
			return wsbrokerclient.NewRawEvent(EventDeviceMetadataResponse, "rfid-daemon", "test-client", DeviceMetadataResponseData{
				Status:   "ok",
				DeviceID: "reader-rfid",
			})
		case EventBarcodeGetDeviceMetadata:
			return wsbrokerclient.NewRawEvent(EventBarcodeDeviceMetadataResponse, "barcode-daemon", "test-client", BarcodeDeviceMetadataResponseData{
				Status:   "ok",
				DeviceID: "scanner-barcode",
			})
		}
		return nil, nil
	}

	client, err := New(fakeBroker, WithDefaultTarget("rfid-daemon"))
	require.NoError(t, err)

	ctx := context.Background()

	// Write Tag
	writeResp, err := client.WriteTag(ctx, "rfid-daemon", NewWriteTagRequest("ITEM-1", "E001"))
	require.NoError(t, err)
	assert.True(t, writeResp.Data.IsSuccess())

	// Write AFI
	afiResp, err := client.SetAFISecured(ctx, "rfid-daemon", "E001")
	require.NoError(t, err)
	assert.True(t, afiResp.Data.IsSecured())

	// RFID Device Metadata
	rfidMeta, err := client.GetDeviceMetadata(ctx, "rfid-daemon")
	require.NoError(t, err)
	assert.Equal(t, "reader-rfid", rfidMeta.Data.DeviceID)

	// Barcode Device Metadata
	bcMeta, err := client.GetBarcodeDeviceMetadata(ctx, "barcode-daemon")
	require.NoError(t, err)
	assert.Equal(t, "scanner-barcode", bcMeta.Data.DeviceID)
}

func TestLibraryClient_Unsubscribe(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	count := 0
	unsub := client.OnTagRead(func(evt *TagReadEvent) {
		count++
	})

	tagEvt, _ := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", TagReadData{
		UID:    "E001",
		ItemID: "ITEM1",
	})
	fakeBroker.emitIncomingEvent(tagEvt)
	assert.Equal(t, 1, count)

	unsub()

	fakeBroker.emitIncomingEvent(tagEvt)
	assert.Equal(t, 1, count)
}

func TestLibraryClient_GateStatusDispatch(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	var gateStatusReceived *GateStatusEvent
	var gateReaderScopedReceived *GateStatusEvent
	var anyRFIDReceived []any

	client.OnGateStatus(func(evt *GateStatusEvent) {
		gateStatusReceived = evt
	})
	client.OnGateStatusForReader("gate-01", func(evt *GateStatusEvent) {
		gateReaderScopedReceived = evt
	})
	client.OnAnyRFIDEvent(func(evt any) {
		anyRFIDReceived = append(anyRFIDReceived, evt)
	})

	rawEvt, err := wsbrokerclient.NewRawEvent(EventGateStatus, "rfid-daemon", "test-client", GateStatusData{
		ReaderID: "gate-01",
		Counters: []GateCounter{
			{
				Address:           GateAddress{PortType: 1, BusAddress: 1},
				Detector1Counter1: 12,
				Detector1Counter2: 8,
			},
		},
		Diagnostics: []GateDiagnostic{
			{
				Address:       GateAddress{PortType: 1, BusAddress: 1},
				InternalError: 0,
				RFDetect:      1,
			},
		},
		Status: "ok",
	})
	require.NoError(t, err)

	fakeBroker.emitIncomingEvent(rawEvt)

	require.NotNil(t, gateStatusReceived)
	assert.Equal(t, "gate-01", gateStatusReceived.Data.GetReaderID())
	assert.Len(t, gateStatusReceived.Data.Counters, 1)
	assert.Equal(t, 12, gateStatusReceived.Data.Counters[0].Detector1Counter1)

	require.NotNil(t, gateReaderScopedReceived)
	assert.Equal(t, "gate-01", gateReaderScopedReceived.Data.GetReaderID())

	assert.Len(t, anyRFIDReceived, 1)
}

func TestLibraryClient_GateStatusSubscription(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, unsub, err := client.SubscribeGateStatus(ctx, "rfid")
	require.NoError(t, err)
	defer unsub()

	rawEvt, err := wsbrokerclient.NewRawEvent(EventGateStatus, "rfid-daemon", "test-client", GateStatusData{
		ReaderID: "gate-01",
		Counters: []GateCounter{
			{
				Address:           GateAddress{PortType: 1, BusAddress: 1},
				Detector1Counter1: 100,
			},
		},
	})
	require.NoError(t, err)
	rawEvt.Channel = "rfid"

	fakeBroker.emitIncomingEvent(rawEvt)

	select {
	case evt := <-ch:
		require.NotNil(t, evt)
		assert.Equal(t, "gate-01", evt.Data.GetReaderID())
		assert.Equal(t, 100, evt.Data.Counters[0].Detector1Counter1)
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for gate status event on channel")
	}
}

func TestLibraryClient_HandlerRegistry_Generics(t *testing.T) {
	var reg HandlerRegistry[func(int)]
	assert.Equal(t, 0, reg.Len())

	calls1, calls2 := 0, 0
	h1 := func(n int) { calls1 += n }
	h2 := func(n int) { calls2 += n }

	unsub1 := reg.Register(h1)
	unsub2 := reg.Register(h2)
	assert.Equal(t, 2, reg.Len())

	for _, h := range reg.Snapshot() {
		h(5)
	}
	assert.Equal(t, 5, calls1)
	assert.Equal(t, 5, calls2)

	unsub1()
	assert.Equal(t, 1, reg.Len())

	for _, h := range reg.Snapshot() {
		h(3)
	}
	assert.Equal(t, 5, calls1) // unchanged
	assert.Equal(t, 8, calls2)

	unsub2()
	assert.Equal(t, 0, reg.Len())

	// Registering nil is safe
	unsubNil := reg.Register(nil)
	assert.NotNil(t, unsubNil)
	unsubNil()
}

func TestLibraryClient_GenericSubscribeHelper(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, unsub, err := Subscribe(ctx, "rfid", client.OnTagRead)
	require.NoError(t, err)
	defer unsub()

	rawEvt, err := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-daemon", "test-client", TagReadData{
		UID:      "GEN-01",
		ItemID:   "BOOK-999",
		ReaderID: "desk-1",
	})
	require.NoError(t, err)
	rawEvt.Channel = "rfid"

	fakeBroker.emitIncomingEvent(rawEvt)

	select {
	case evt := <-ch:
		require.NotNil(t, evt)
		assert.Equal(t, "GEN-01", evt.Data.UID)
		assert.Equal(t, "BOOK-999", evt.Data.ItemID)
		assert.Equal(t, "desk-1", evt.Data.GetReaderID())
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for tag read event on generic subscribe channel")
	}
}

func TestLibraryClient_ReaderSourceFallback(t *testing.T) {
	fakeBroker := newFakeBroker("test-client")
	client, err := New(fakeBroker)
	require.NoError(t, err)

	var receivedTag *TagReadEvent
	client.OnTagRead(func(evt *TagReadEvent) {
		receivedTag = evt
	})

	// Event without ReaderID in payload, but with Source set to "rfid-source-01"
	rawEvt, err := wsbrokerclient.NewRawEvent(EventTagRead, "rfid-source-01", "test-client", TagReadData{
		UID:    "TAG-WITHOUT-READER",
		ItemID: "ITEM-01",
	})
	require.NoError(t, err)

	fakeBroker.emitIncomingEvent(rawEvt)

	require.NotNil(t, receivedTag)
	assert.Equal(t, "rfid-source-01", receivedTag.Data.GetReaderID())
}
