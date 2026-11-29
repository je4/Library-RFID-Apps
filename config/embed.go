package config

import _ "embed"

//go:embed rfidex.toml
var RFIDexConfigTOML string

// LibraryDeskConfigTOML is kept for backwards compatibility.
var LibraryDeskConfigTOML = RFIDexConfigTOML

//go:embed barcode-headless.toml
var BarcodeHeadlessConfigTOML string

//go:embed almaproxy.toml
var AlmaProxyConfigTOML string

//go:embed selfcheckout.toml
var SelfcheckoutConfigTOML string

//go:embed gatesaver.toml
var GatesaverConfigTOML string

//go:embed mockreader.toml
var MockreaderConfigTOML string
