package main

import (
	"emperror.dev/errors"
	"github.com/BurntSushi/toml"
	"github.com/je4/Library-RFID-Apps/config"
	"github.com/je4/Library-RFID-Apps/pkg/desk"
	"github.com/je4/Library-RFID-Apps/pkg/web"
	utilsconfig "github.com/je4/utils/v2/pkg/config"
	"go.ub.unibas.ch/cloud/certloader/v2/pkg/loader"
)

// ThemeConfig defines explicit light and dark themes to use for auto/light/dark switching.
type ThemeConfig struct {
	Dark  string `toml:"dark"`
	Light string `toml:"light"`
}

// WebserviceConfig is an alias for desk.WebserviceConfig.
type WebserviceConfig = desk.WebserviceConfig

// InventoryConfig is an alias for desk.InventoryConfig.
type InventoryConfig = desk.InventoryConfig

type ElasticSearchConfig struct {
	Endpoint []string              `toml:"endpoint"`
	Index    string                `toml:"index"`
	APIKey   utilsconfig.EnvString `toml:"apikey"`
}

// RFIDexConfig defines configuration parameters for the rfidex application.
//
// Fields:
//   - Addr: Local listen address for the HTTP web server (e.g. "localhost:8762").
//   - ExtAddr: External address for links and display (e.g. "http://localhost:8762").
//   - Name: Unique client identifier (e.g. "rfidex-01") for WSBroker authorization.
//   - WSBroker: Target broker WebSocket endpoint URL (e.g. "https://localhost:8765").
//   - Channels: List of WSBroker channels to subscribe on connect (e.g. ["all", "intern", "rfid"]).
//   - DefaultISIL: Default ISIL identifier formatted as <Country>-<ISIL> (e.g. "CH-000001").
//   - DefaultAFI: Default AFI hex byte (e.g. "07" for secured, "C2" for unsecured).
//   - MaxTags: Maximum number of scanned tags to retain in memory (default: 100).
//   - ReadLimit: Maximum WebSocket message read limit in bytes (optional).
//   - Themes: Explicit light and dark themes (optional).
//   - Inventory: Configuration for RFID inventory mode and webservice dispatching.
//   - ClientTLS: mTLS configuration via certloader (MiniVault, File, Env, Dev, or ACME).
//   - WebTLS: TLS configuration for the local web server.
type RFIDexConfig struct {
	Addr          string                    `toml:"addr"`
	ExtAddr       string                    `toml:"extaddr"`
	Name          string                    `toml:"name"`
	WSBroker      string                    `toml:"wsbroker"`
	Channels      []string                  `toml:"channels"`
	GateChannels  []string                  `toml:"gate_channels"`
	DefaultISIL   string                    `toml:"default_isil"`
	DefaultAFI    string                    `toml:"default_afi"`
	MaxTags       int                       `toml:"max_tags"`
	ReadLimit     int64                     `toml:"read_limit"`
	Themes        ThemeConfig               `toml:"themes"`
	Inventory     desk.InventoryConfig      `toml:"inventory"`
	ElasticSearch ElasticSearchConfig       `toml:"elasticsearch"`
	SourceRecords []web.SourceRecordMapping `toml:"source_records"`
	ClientTLS     loader.Config             `toml:"clienttls"`
	WebTLS        loader.Config             `toml:"webtls"`
}

// DeskAppConfig is an alias for RFIDexConfig for backwards compatibility.
type DeskAppConfig = RFIDexConfig

// Config is an alias for RFIDexConfig.
type Config = RFIDexConfig

// LoadConfig loads the RFIDexConfig from the specified TOML file path, or falls back
// to the embedded default configuration (config/rfidex.toml) if path is empty.
func LoadConfig(path string) (*RFIDexConfig, error) {
	conf := &RFIDexConfig{}
	if path == "" {
		if _, err := toml.Decode(config.RFIDexConfigTOML, conf); err != nil {
			return nil, errors.Wrap(err, "cannot decode embedded default config")
		}
		return conf, nil
	}
	if _, err := toml.DecodeFile(path, conf); err != nil {
		return nil, errors.Wrapf(err, "cannot decode toml file '%s'", path)
	}
	return conf, nil
}
