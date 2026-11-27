// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"fmt"
)

const (
	VIRTUALIZE = "com.microstacks.virtualize"
	ENABLE     = "com.microstacks.virtualize.enable"
	MIDDLEWARE = "com.microstacks.middleware"
	PORT       = "com.microstacks.port"
	PRIORITY   = "com.microstacks.priority"
	TLS        = "com.microstacks.tls"
	SECURE     = "com.microstacks.secure"
	CERT       = "com.microstacks.cert"
	RESOLVER   = "com.microstacks.resolver"
	DOMAIN     = "com.microstacks.domain"
	HOST       = "com.microstacks.host"
	ROUTE      = "com.microstacks.route"
	RULE       = "com.microstacks.rule"
	REPLACE    = "com.microstacks.replace"
	STRIP      = "com.microstacks.strip"
	ROUTING    = "com.microstacks.network"
)

const (
	ABSOLUTE int = iota
	RELATIVE
)

type Virtualize struct {
	Gateway Block
}

func (virtualize Virtualize) Apply(b Block) (Block, error) {
	debug("[%s] Virtualizing Block %s\n", b.spec().Hash, b.spec().Path)
	var key, value string

	spec := b.spec()

	key = virtualize.Gateway.spec().Labels[VIRTUALIZE]
	value = virtualize.Gateway.spec().Labels[ENABLE]
	spec.Labels[key] = value

	if virtualize.Gateway.spec().Labels[SECURE] == "true" {
		key = fmt.Sprintf(virtualize.Gateway.spec().Labels[TLS], spec.Hash)
		spec.Labels[key] = "true"

		key = fmt.Sprintf(virtualize.Gateway.spec().Labels[CERT], spec.Hash)
		value = virtualize.Gateway.spec().Labels[RESOLVER]
		spec.Labels[key] = value
	}
	return b, nil
}
