package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Open-LibraryConnect/go-libraryclient/pkg/libraryclient"
	"github.com/je4/Library-RFID-Apps/pkg/catalog"
	"github.com/je4/Library-RFID-Apps/pkg/desk"
	"github.com/je4/Library-RFID-Apps/pkg/web"
	"github.com/je4/utils/v2/pkg/zLogger"
	"github.com/rs/zerolog"
	"go.ub.unibas.ch/library-infrastructure/wsbrokerclient"
)

var configfile = flag.String("config", "", "location of toml configuration file")

func main() {
	flag.Parse()

	// 1. Load application configuration (from file or embedded default)
	conf, err := LoadConfig(*configfile)
	if err != nil {
		log.Fatalf("cannot load configuration: %v", err)
	}

	// 2. Initialize structured logging
	output := zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}
	loggerZero := zerolog.New(output).With().Timestamp().Str("app", "rfidex").Logger()
	var logger zLogger.ZLogger = &loggerZero

	elasticClient, err := newElasticClient(conf.ElasticSearch)
	if err != nil {
		logger.Fatal().Err(err).Msg("cannot initialize Elasticsearch client")
	}
	var catalogSearch func(context.Context, string) ([]catalog.Book, error)
	if elasticClient != nil {
		catalogSearch = func(ctx context.Context, barcode string) ([]catalog.Book, error) {
			return catalog.SearchByBarcode(ctx, elasticClient, conf.ElasticSearch.Index, barcode)
		}
	}

	addr := conf.Addr
	if addr == "" {
		addr = "localhost:8762"
	}
	extAddr := conf.ExtAddr
	if extAddr == "" {
		extAddr = fmt.Sprintf("http://%s", addr)
	}

	// Initialize ISIL list
	isilList, err := desk.LoadISILList(logger)
	if err != nil {
		logger.Fatal().Err(err).Msg("cannot load ISIL list")
	}

	// 3. Initialize in-memory Event Hub
	maxTags := conf.MaxTags
	if maxTags <= 0 {
		maxTags = 100
	}
	hub := desk.NewHub(maxTags, isilList)
	hubCtx, hubCancel := context.WithCancel(context.Background())
	defer hubCancel()
	hub.Start(hubCtx)

	// 4. Initialize Web Controller with embedded templates and assets
	webCtrl, err := web.NewController(web.Config{
		CatalogSearch: catalogSearch,
		SourceRecords: conf.SourceRecords,
		Addr:          addr,
		ExtAddr:       extAddr,
		ClientName:    conf.Name,
		WSBroker:      conf.WSBroker,
		Channels:      conf.Channels,
		GateChannels:  conf.GateChannels,
		DefaultISIL:   conf.DefaultISIL,
		DefaultAFI:    conf.DefaultAFI,
		ThemeLight:    conf.Themes.Light,
		ThemeDark:     conf.Themes.Dark,
		Inventory:     conf.Inventory,
		Hub:           hub,
		ISILList:      isilList,
		Logger:        logger,
	})
	if err != nil {
		logger.Fatal().Err(err).Msg("cannot initialize web controller")
	}

	// 5. Initialize WSBroker and RFID Client
	brokerCfg := wsbrokerclient.DefaultConfig()
	brokerCfg.Endpoint = conf.WSBroker
	brokerCfg.ClientName = conf.Name
	brokerCfg.AutoReconnect = true
	brokerCfg.Logger = logger

	if conf.ReadLimit > 0 {
		brokerCfg.ReadLimit = conf.ReadLimit
	}
	var allChannels []string
	channelSet := make(map[string]bool)
	for _, ch := range conf.Channels {
		if ch != "" && !channelSet[ch] {
			channelSet[ch] = true
			allChannels = append(allChannels, ch)
		}
	}
	for _, ch := range conf.GateChannels {
		if ch != "" && !channelSet[ch] {
			channelSet[ch] = true
			allChannels = append(allChannels, ch)
		}
	}
	if len(allChannels) > 0 {
		brokerCfg.InitialChannels = allChannels
	}
	if conf.ClientTLS.Type != "" || conf.ClientTLS.File != nil || conf.ClientTLS.Vault != nil || conf.ClientTLS.Dev != nil || conf.ClientTLS.Env != nil || conf.ClientTLS.ACME != nil {
		brokerCfg.TLSCertLoader = &conf.ClientTLS
	}

	rfidOpts := []libraryclient.Option{
		libraryclient.WithLogger(logger),
	}

	rfidCli, err := libraryclient.NewFromConfig(brokerCfg, rfidOpts...)
	if err != nil {
		logger.Fatal().Err(err).Msg("cannot initialize rfid client")
	}
	webCtrl.SetRFIDClient(rfidCli)

	// 6. Register event listeners for tag scans and antenna field events
	if brokerCli := rfidCli.BrokerClient(); brokerCli != nil {
		brokerCli.OnEvent(func(rawEvt *wsbrokerclient.RawEvent) {
			webCtrl.HandleWSActivity()
		})
	}

	rfidCli.OnTagRead(func(tag *libraryclient.TagReadEvent) {
		logger.Info().
			Str("id", tag.ID).
			Str("refId", tag.RefID).
			Str("uid", tag.Data.UID).
			Str("itemId", tag.Data.ItemID).
			Str("isil", tag.Data.ISIL).
			Str("reader", tag.Data.ReaderID).
			Str("source", tag.Source).
			Str("channel", tag.Channel).
			Str("afi", tag.Data.AFI).
			Bool("crcOk", tag.Data.IsCRCValidStatus()).
			Msg("NFC/RFID tag scanned")

		webCtrl.HandleTagRead(tag)
	})

	rfidCli.OnTagsCleared(func(cleared *libraryclient.TagsClearedEvent) {
		logger.Info().
			Str("id", cleared.ID).
			Str("refId", cleared.RefID).
			Msg("RFID antenna field cleared (tags removed)")
		webCtrl.HandleTagsCleared()
	})

	rfidCli.OnBarcodeRead(func(barcodeEvt *libraryclient.BarcodeReadEvent) {
		logger.Info().
			Str("id", barcodeEvt.ID).
			Str("barcode", barcodeEvt.Data.Barcode).
			Str("itemId", barcodeEvt.Data.ItemID).
			Str("reader", barcodeEvt.Data.ReaderID).
			Str("symbology", barcodeEvt.Data.Symbology).
			Str("channel", barcodeEvt.Channel).
			Msg("Barcode scanned via barcode-headless")

		webCtrl.HandleBarcodeRead(barcodeEvt)
	})

	rfidCli.OnWriteTagResponse(func(resp *libraryclient.WriteTagResponse) {
		if resp.Data.IsSuccess() {
			logger.Info().
				Str("id", resp.ID).
				Str("refId", resp.RefID).
				Str("uid", resp.Data.UID).
				Str("itemId", resp.Data.ItemID).
				Str("isil", resp.Data.ISIL).
				Str("afi", resp.Data.AFI).
				Msg("RFID tag write response received: success")
		} else {
			logger.Warn().
				Str("id", resp.ID).
				Str("refId", resp.RefID).
				Str("uid", resp.Data.UID).
				Str("itemId", resp.Data.ItemID).
				Str("error", resp.Data.GetError()).
				Msg("RFID tag write response received: failed")
		}
	})

	rfidCli.OnWriteAFIResponse(func(resp *libraryclient.WriteAFIResponse) {
		secStatus := libraryclient.AFISecurityStatus(resp.Data.AFI)
		if secStatus == "" {
			secStatus = resp.Data.AFI
		}
		if resp.Data.IsSuccess() {
			logEvt := logger.Info().
				Str("id", resp.ID).
				Str("refId", resp.RefID).
				Str("afi", resp.Data.AFI).
				Str("securityStatus", secStatus)
			if len(resp.Data.SuccessfulUIDs) > 0 {
				logEvt = logEvt.Strs("successfulUids", resp.Data.SuccessfulUIDs)
			} else if resp.Data.UID != "" {
				logEvt = logEvt.Str("uid", resp.Data.UID)
			}
			logEvt.Msg("RFID AFI security update confirmed")
		} else if resp.Data.IsPartial() {
			logger.Warn().
				Str("id", resp.ID).
				Str("refId", resp.RefID).
				Str("afi", resp.Data.AFI).
				Strs("successfulUids", resp.Data.SuccessfulUIDs).
				Interface("failedUids", resp.Data.FailedUIDs).
				Str("error", resp.Data.GetError()).
				Msg("RFID AFI security update partially succeeded")
		} else {
			logger.Warn().
				Str("id", resp.ID).
				Str("refId", resp.RefID).
				Str("uid", resp.Data.UID).
				Str("afi", resp.Data.AFI).
				Str("error", resp.Data.GetError()).
				Msg("RFID AFI security update failed")
		}
		webCtrl.HandleWriteAFIResponse(resp)
	})

	// 7. Start Web Server in background
	var wg sync.WaitGroup
	webCtrl.Start(&wg)

	// 8. Connect to WSBroker
	if err := rfidCli.Connect(context.Background()); err != nil {
		logger.Warn().Err(err).Msg("failed to initiate initial connection to wsbroker")
	}

	fmt.Println("==================================================")
	fmt.Printf(" Library Desk Web Application Started\n")
	fmt.Printf(" Client:    %s\n", conf.Name)
	fmt.Printf(" Broker:    %s\n", conf.WSBroker)
	fmt.Printf(" Channels:  %v\n", conf.Channels)
	if len(conf.GateChannels) > 0 {
		fmt.Printf(" Gate Ch.:  %v\n", conf.GateChannels)
	}
	fmt.Printf(" Web UI:    %s (%s/desk)\n", extAddr, extAddr)
	fmt.Printf(" Alma SOAP: %s/TagService\n", extAddr)
	fmt.Printf(" SSE Stream:%s/events\n", extAddr)
	fmt.Println("==================================================")
	fmt.Println("Press Ctrl+C to terminate...")

	// 9. Await termination signals for graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	<-done

	fmt.Println("\nShutting down gracefully...")
	hubCancel()
	hub.Close()

	if err := rfidCli.Close(); err != nil {
		logger.Warn().Err(err).Msg("error closing rfid client")
	}

	webCtrl.GracefulStop()
	wg.Wait()

	fmt.Println("Library Desk stopped.")
}
