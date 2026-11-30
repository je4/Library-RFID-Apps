# libraryclient

`libraryclient` is a high-level, production-grade Go client library designed for interacting with RFID reader/writer daemons (`rfid-headless`), security gates, and serial barcode scanners (`barcode-headless`) over **WSBroker**.

It provides interface-segregated abstractions, a minimal decoupled transport layer, fluent scoped action helpers, and first-class event handling.

---

## Key Features

* **Minimal Decoupled Transport Layer:** Built against a lightweight `Transport` interface, allowing straightforward unit testing and mock transport injection without network dependencies or broker daemons.
* **Interface Segregation (ISP):** Clear separation into `Lifecycle`, `RFIDController`, `BarcodeController`, `EventSubscriber`, and unified `Client` interfaces.
* **Ergonomic Scoped Helpers:** Fluent APIs (`client.RFID("target").ForReader("reader-1")` and `client.Barcode("target")`) eliminate repetitive boilerplate code.
* **ISO 28560 & AFI Management:** Full support for ISO 28560-2 library transponders, multi-part items, and Application Family Identifier (AFI) security byte operations (Secured `07`, Unsecured `C2`).
* **High-Throughput Streaming & Batching:** Streamed multi-tag programming and batch AFI updates over correlated session channels.
* **Security Gate & People Counter Monitoring:** Real-time gate telemetry, diagnostic reports, and passage counter tracking.
* **Thread-Safe Event Registries:** Type-safe event routing with case-insensitive reader-level filtering and clean unsubscription functions.

---

## Architecture Overview

```mermaid
classDiagram
    direction TB

    class Transport {
        <<interface>>
        +ClientName() string
        +Send(ctx, evt) error
        +Request(ctx, evt) (*RawEvent, error)
        +RequestN(ctx, evt, num, ch) error
        +Request0(ctx, evt) error
        +OnEvent(handler) UnsubscribeFunc
        +Connect(ctx) error
        +ConnectSync(ctx) error
        +Close() error
    }

    class Lifecycle {
        <<interface>>
        +Connect(ctx) error
        +ConnectSync(ctx) error
        +Close() error
        +ClientName() string
        +Transport() Transport
        +RawClient() Transport
    }

    class RFIDController {
        <<interface>>
        +RFID(target) *RFIDHelper
        +GetDeviceMetadata(ctx, target) (*DeviceMetadataResponse, error)
        +WriteTag(ctx, target, req) (*WriteTagResponse, error)
        +WriteAFI(ctx, target, req) (*WriteAFIResponse, error)
        +SubscribeTags(ctx, channel) (chan, UnsubscribeFunc, error)
    }

    class BarcodeController {
        <<interface>>
        +Barcode(target) *BarcodeHelper
        +GetBarcodeDeviceMetadata(ctx, target) (*BarcodeDeviceMetadataResponse, error)
        +SubscribeBarcodes(ctx, channel) (chan, UnsubscribeFunc, error)
    }

    class EventSubscriber {
        <<interface>>
        +OnTagRead(handler) UnsubscribeFunc
        +OnTagsCleared(handler) UnsubscribeFunc
        +OnGateStatus(handler) UnsubscribeFunc
        +OnBarcodeRead(handler) UnsubscribeFunc
        +HandleEvent(evt) (any, error)
    }

    class Client {
        <<interface>>
        +ForReader(readerID) Client
        +DefaultReaderID() string
        +BrokerClient() ClientInterface
    }

    class LibraryClient {
        -transport Transport
        -config *clientConfig
        -logger ZLogger
        +RFID(target) *RFIDHelper
        +Barcode(target) *BarcodeHelper
        +ForReader(readerID) Client
    }

    class RFIDHelper {
        -client RFIDController
        -target string
        -readerID string
        +ForReader(readerID) *RFIDHelper
        +Write(ctx, uid, itemID, isil, afi) (*WriteTagResponse, error)
        +WriteBatch(ctx, tags) (*WriteTagResponse, error)
        +SecureTag(ctx, uid) (*WriteAFIResponse, error)
        +UnsecureTag(ctx, uid) (*WriteAFIResponse, error)
        +GetMetadata(ctx) (*DeviceMetadataResponse, error)
    }

    class BarcodeHelper {
        -client BarcodeController
        -target string
        -readerID string
        +ForReader(readerID) *BarcodeHelper
        +GetMetadata(ctx) (*BarcodeDeviceMetadataResponse, error)
        +Subscribe(ctx, channel) (chan, UnsubscribeFunc, error)
    }

    Lifecycle <|-- Client
    RFIDController <|-- Client
    BarcodeController <|-- Client
    EventSubscriber <|-- Client

    Client <|.. LibraryClient
    LibraryClient --> Transport : delegates via
    LibraryClient ..> RFIDHelper : creates
    LibraryClient ..> BarcodeHelper : creates
```

---

## Installation

```bash
go get github.com/je4/Library-RFID-Apps/pkg/libraryclient
```

---

## Quickstart

### 1. Connecting and Listening for Events

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/je4/Library-RFID-Apps/pkg/libraryclient"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
)

func main() {
	cfg := wsbrokerclient.DefaultConfig()
	cfg.Endpoint = "wss://localhost:8080/ws"
	cfg.ClientName = "desk-station-01"

	client, err := libraryclient.NewFromConfig(cfg,
		libraryclient.WithChannels("all", "rfid", "barcode"),
		libraryclient.WithDefaultTarget("rfid-headless-01"),
		libraryclient.WithDefaultReaderID("pad-01"),
	)
	if err != nil {
		log.Fatalf("Failed to initialize client: %v", err)
	}

	// Register RFID tag scan listener
	client.OnTagRead(func(evt *libraryclient.TagReadEvent) {
		fmt.Printf("RFID Tag Read: ItemID=%s, UID=%s, AFI=%s (Secured=%v)\n",
			evt.Data.ItemID, evt.Data.UID, evt.Data.AFI, evt.Data.IsSecured())
	})

	// Register Barcode scan listener
	client.OnBarcodeRead(func(evt *libraryclient.BarcodeReadEvent) {
		fmt.Printf("Barcode Read: %s (Symbology: %s, Reader: %s)\n",
			evt.Data.Barcode, evt.Data.Symbology, evt.Data.ReaderID)
	})

	// Connect to broker
	ctx := context.Background()
	if err := client.Connect(ctx); err != nil {
		log.Fatalf("Connection failed: %v", err)
	}
	defer client.Close()

	select {}
}
```

---

## Fluent Scoped Operations

`libraryclient` provides fluent helpers for targeting specific daemons and logical readers.

### RFID Tag Programming & Security (Check-In / Check-Out)

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

rfid := client.RFID("rfid-headless-01").ForReader("pad-01")

// 1. Program a transponder (UID, ItemID, ISIL, AFI)
writeResp, err := rfid.Write(ctx, "E004010000000001", "31145000123456", "CH-000001-1", libraryclient.AFISecured)
if err != nil {
    log.Fatalf("Tag write failed: %v", err)
}
if writeResp.Data.IsSuccess() {
    log.Println("Tag programmed successfully!")
}

// 2. Check-out item: deactivate EAS security byte (set to AFI "C2")
afiResp, err := rfid.UnsecureTag(ctx, "E004010000000001")
if err != nil {
    log.Fatalf("Check-out failed: %v", err)
}
log.Printf("Security status: %s (AFI=%s)", afiResp.Data.SecurityStatus(), afiResp.Data.AFI)

// 3. Check-in item: activate EAS security byte (set to AFI "07")
secResp, err := rfid.SecureTag(ctx, "E004010000000001")
if err != nil {
    log.Fatalf("Check-in failed: %v", err)
}
log.Printf("Security status: %s (AFI=%s)", secResp.Data.SecurityStatus(), secResp.Data.AFI)
```

### Barcode Scanner Control

```go
barcode := client.Barcode("barcode-headless-01").ForReader("handheld-01")

// Query scanner status and hardware port
meta, err := barcode.GetMetadata(ctx)
if err != nil {
    log.Printf("Failed to get scanner metadata: %v", err)
} else {
    log.Printf("Scanner model: %s on port %s", meta.Data.DeviceType, meta.Data.Port)
}
```

---

## Interaction Flows

### RFID Tag Reading & Check-Out Workflow

```mermaid
sequenceDiagram
    autonumber
    actor User as Patron / Librarian
    participant Daemon as rfid-headless
    participant Broker as WSBroker
    participant Client as LibraryClient
    participant App as Desk Application

    User->>Daemon: Place item on RFID Pad
    Daemon->>Broker: Event: rfid/tag_read (UID, ItemID, AFI="07")
    Broker->>Client: Broadcast rfid/tag_read
    Client->>App: OnTagRead(evt)
    App->>App: Verify loan permissions in LMS (SIP2 / Alma)
    App->>Client: client.RFID("rfid-01").UnsecureTag(ctx, UID)
    Client->>Broker: Request: rfid/write_afi (UID, AFI="C2")
    Broker->>Daemon: Forward rfid/write_afi
    Daemon->>Daemon: Write ISO transponder block
    Daemon-->>Broker: Response: rfid/write_afi_response (Status="ok", AFI="C2")
    Broker-->>Client: Correlated Response
    Client-->>App: WriteAFIResponse (Success)
    App-->>User: Visual Check-out Confirmation
```

### Batch Tag Programming Flow

```mermaid
sequenceDiagram
    autonumber
    participant App as Inventory / Catalog App
    participant Client as LibraryClient
    participant Broker as WSBroker
    participant Daemon as rfid-headless

    App->>Client: rfid.WriteBatch(ctx, items...)
    Client->>Broker: Request: rfid/write_tag (Items list, Session ID)
    Broker->>Daemon: Forward rfid/write_tag
    loop For each transponder
        Daemon->>Daemon: Encode ISO 28560 data & write blocks
    end
    Daemon-->>Broker: Response: rfid/write_tag_response (SuccessfulUIDs, Status)
    Broker-->>Client: Correlated Response
    Client-->>App: *WriteTagResponse
```

### Gate Telemetry & People Counter Monitoring

```mermaid
sequenceDiagram
    autonumber
    participant Gate as RFID Security Gate
    participant Daemon as rfid-headless (Gate Daemon)
    participant Broker as WSBroker
    participant Client as LibraryClient
    participant Monitor as Gatesaver / Monitoring Service

    loop Periodic / On-Event Polling
        Gate->>Daemon: Raw RS485 / Ethernet telemetry
        Daemon->>Broker: Event: rfid.gate.status (Counters, Diagnostic, Passage)
        Broker->>Client: Live Event Stream
        Client->>Monitor: OnGateStatus(evt)
        Monitor->>Monitor: Record passage counts & alarm telemetry
    end
```

---

## Testing with Custom Transports

Because `libraryclient` depends on the minimal `Transport` interface, unit tests do not require setting up a live websocket broker:

```go
package myapp_test

import (
	"context"
	"testing"

	"github.com/je4/Library-RFID-Apps/pkg/libraryclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient/pkg/event"
)

type MockTransport struct {
	lastEvent *event.RawEvent
}

func (m *MockTransport) ClientName() string                                    { return "test-app" }
func (m *MockTransport) Send(ctx context.Context, evt *event.RawEvent) error  { return nil }
func (m *MockTransport) Request(ctx context.Context, evt *event.RawEvent) (*event.RawEvent, error) {
	m.lastEvent = evt
	return wsbrokerclient.NewRawEvent(libraryclient.EventWriteAFIResponse, "daemon", "test-app", libraryclient.WriteAFIResponseData{
		Status: "ok",
		UID:    "E004010000000001",
		AFI:    libraryclient.AFIUnsecured,
	})
}
func (m *MockTransport) RequestN(ctx context.Context, evt *event.RawEvent, num int, ch chan *event.RawEvent) error {
	defer close(ch)
	return nil
}
func (m *MockTransport) Request0(ctx context.Context, evt *event.RawEvent) error { return nil }
func (m *MockTransport) OnEvent(h wsbrokerclient.EventHandler) wsbrokerclient.UnsubscribeFunc {
	return func() {}
}
func (m *MockTransport) Connect(ctx context.Context) error     { return nil }
func (m *MockTransport) ConnectSync(ctx context.Context) error { return nil }
func (m *MockTransport) Close() error                          { return nil }

func TestCheckoutService(t *testing.T) {
	transport := &MockTransport{}
	client, err := libraryclient.New(transport)
	require.NoError(t, err)

	resp, err := client.RFID("rfid-01").UnsecureTag(context.Background(), "E004010000000001")
	require.NoError(t, err)
	assert.True(t, resp.Data.IsSuccess())
	assert.Equal(t, libraryclient.AFIUnsecured, resp.Data.AFI)
}
```

---

## Wire Event & Payload Reference

| Event Wire Name | Payload Request Type | Payload Response Type | Description |
|---|---|---|---|
| `rfid/tag_read` | — | `TagReadData` | Transponder detected on RFID reader antenna. |
| `rfid/tags_cleared` | — | `TagsClearedData` | Transponders removed from RFID reader antenna. |
| `rfid/get_device_metadata` | `DeviceMetadataRequest` | `DeviceMetadataResponseData` | Hardware model, firmware, and diagnostic inquiry. |
| `rfid/write_tag` | `WriteTagRequest` | `WriteTagResponseData` | Program ISO 28560-2 library metadata blocks. |
| `rfid/write_afi` | `WriteAFIRequest` | `WriteAFIResponseData` | Write / toggle transponder AFI security byte. |
| `rfid.gate.status` | — | `GateStatusData` | Security gate passage counters and diagnostics. |
| `barcode/read` | — | `BarcodeReadData` | Barcode scanned from serial / USB handheld. |
| `barcode/get_device_metadata` | `BarcodeDeviceMetadataRequest` | `BarcodeDeviceMetadataResponseData` | Barcode scanner connection and serial port report. |

---

## License

This software is distributed under the Apache License 2.0. See the root `LICENSE` file for details.
