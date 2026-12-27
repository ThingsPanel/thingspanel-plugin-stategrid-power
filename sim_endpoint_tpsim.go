// Copyright (C) 2026 Feiyu
// SPDX-License-Identifier: GPL-3.0-only
// Modified for ThingsPanel by ThingsPanel contributors, 2026-12-27.
//go:build tpsim

package main

import (
	"net/url"
	"os"
)

func init() {
	if v := os.Getenv("TP_STATEGRID_TEST_API_BASE"); v != "" {
		u, e := url.Parse(v)
		if e == nil && u.Scheme == "http" && (u.Hostname() == "sim-stategrid-power" || u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost") {
			stateGridAPIBase = v
		}
	}
}
