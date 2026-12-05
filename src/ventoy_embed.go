package main

import _ "embed"

// ventoyEmbedded is the official Ventoy 1.1.18 Windows package (Ventoy2Disk.exe,
// boot files and disk images), stripped of the parts Xboot does not use.
// Ventoy is free software under GPLv3 (https://www.ventoy.net); see THIRD_PARTY.txt.
//
//go:embed ventoy_pkg.zip
var ventoyEmbedded []byte
