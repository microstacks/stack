// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package pack

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/microstacks/stack/block"
)

func TestReadOnlyVolumeRoundTrip(t *testing.T) {
	file, err := Decode([]byte(`{"version":1,"image":{"name":"caddy","version":"2"},"volumes":[
		{"source":"microstacks-local-tls","target":"/run/microstacks/tls","readOnly":true},
		{"source":"content","target":"/srv"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	current, err := block.Spec(file.Templates()...).Apply(block.New(block.From("caddy:2")))
	if err != nil {
		t.Fatal(err)
	}
	volumes := Encode(current).Volumes
	if len(volumes) != 2 || !volumes[0].ReadOnly || volumes[1].ReadOnly {
		t.Fatalf("round-tripped volumes = %#v", volumes)
	}
}

func TestConfigManifestRoundTripDoesNotEmbedData(t *testing.T) {
	file, err := Decode([]byte(`{"version":1,"image":{"name":"alpine"},"configs":[
		{"source":"./app.json","target":"/etc/app.json"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	file.Configs[0].Data = []byte("config contents")
	current, err := block.Spec(file.Templates()...).Apply(block.New(block.From("alpine")))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(Encode(current))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte("config contents")) || bytes.Contains(encoded, []byte("Y29uZmlnIGNvbnRlbnRz")) {
		t.Fatalf("encoded config payload: %s", encoded)
	}
	reloaded, err := Decode(encoded)
	if err != nil || len(reloaded.Configs) != 1 || reloaded.Configs[0].Source != "./app.json" ||
		reloaded.Configs[0].Target != "/etc/app.json" || reloaded.Configs[0].Data != nil {
		t.Fatalf("config did not round-trip: %v; %v", reloaded.Configs, err)
	}
}
