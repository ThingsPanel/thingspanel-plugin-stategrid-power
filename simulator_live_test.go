// Copyright (C) 2026 Feiyu
// SPDX-License-Identifier: GPL-3.0-only
// Modified for ThingsPanel by ThingsPanel contributors, 2026-12-27.
//go:build tpsim

package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestSyntheticSimulatorCase(t *testing.T) {
	if os.Getenv("TP_STATEGRID_TEST_API_BASE") == "" {
		t.Skip("set TP_STATEGRID_TEST_API_BASE to run the local synthetic simulator")
	}
	cfg := map[string]any{"source_id": "stategrid-local-sim", "remote_id": "SIM-95598-001", "key_code": "sim-key-code", "token": "sim-authorized-session-token", "access_token": "sim-authorized-bearer-token", "access_deadline": time.Now().Add(24 * time.Hour).Unix(), "user_info": map[string]any{"userId": "sim-user", "loginAccount": "simulator"}}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "SIM-95598-001" {
		t.Fatalf("unexpected synthetic discovery: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if readings[cfg["remote_id"].(string)]["balance_yuan"] != 26.4 || readings[cfg["remote_id"].(string)]["arrears_yuan"] != float64(0) {
		t.Fatalf("unexpected synthetic readings: %#v", readings)
	}
}
