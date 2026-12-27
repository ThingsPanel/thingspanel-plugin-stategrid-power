// Copyright (C) 2026 Feiyu
// SPDX-License-Identifier: GPL-3.0-only
// Modified for ThingsPanel by ThingsPanel contributors, 2026-12-27.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testConfig() map[string]any {
	return map[string]any{"source_id": "house-test", "key_code": "key-code-demo", "token": "authorized-session-token", "access_token": "authorized-bearer-token", "access_deadline": time.Now().Add(time.Hour).Unix(), "user_info": map[string]any{"userId": "sim-user", "loginAccount": "tester"}}
}
func TestDiscoverAndCollectAuthorizedReadOnly(t *testing.T) {
	var gotAccount, gotBalance bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "authorized-session-token") || strings.Contains(string(body), "authorized-bearer-token") {
			t.Error("session token leaked in request body")
		}
		if r.Header.Get("Authorization") != "Bearer "+"authorized-bearer-token"[:len("authorized-bearer-token")/2] || r.Header.Get("t") != "authorized-session-token"[:len("authorized-session-token")/2] {
			t.Errorf("missing session headers auth=%q t=%q", r.Header.Get("Authorization"), r.Header.Get("t"))
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == accountsPath {
			gotAccount = true
			io.WriteString(w, `{"code":"1","data":{"bizrt":{"powerUserList":[{"consNo":"12345","consNo_dst":"12345","proNo":"11","orgNo":"11001","consType":"1","elecTypeCode":"01","newConsName_dst":"测试家庭"}]}}}`)
			return
		}
		if r.URL.Path == balancePath {
			gotBalance = true
			io.WriteString(w, `{"code":"1","data":{"list":[{"consType":"1","accountBalance":"26.40","historyOwe":"0"}]}}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	prevBase, prevHTTP := stateGridAPIBase, stateGridHTTPClient
	stateGridAPIBase = srv.URL
	stateGridHTTPClient = srv.Client()
	defer func() { stateGridAPIBase, stateGridHTTPClient = prevBase, prevHTTP }()
	devices, err := Discover(context.Background(), testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "12345" || devices[0].Name != "测试家庭" {
		t.Fatalf("unexpected devices: %#v", devices)
	}
	cfg := testConfig()
	cfg["remote_id"] = "12345"
	values, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if values["12345"]["balance_yuan"] != 26.4 || values["12345"]["arrears_yuan"] != float64(0) {
		t.Fatalf("unexpected readings: %#v", values)
	}
	if !gotAccount || !gotBalance {
		t.Fatal("expected account and balance calls")
	}
}
func TestRejectExpiredAndUnknownAccount(t *testing.T) {
	cfg := testConfig()
	cfg["access_deadline"] = time.Now().Add(-time.Minute).Unix()
	if _, err := Discover(context.Background(), cfg); err == nil {
		t.Fatal("expected expired session error")
	}
	cfg = testConfig()
	cfg["remote_id"] = "unknown"
	prevBase, prevHTTP := stateGridAPIBase, stateGridHTTPClient
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":"1","data":{"bizrt":{"powerUserList":[]}}}`)
	}))
	defer srv.Close()
	stateGridAPIBase = srv.URL
	stateGridHTTPClient = srv.Client()
	defer func() { stateGridAPIBase, stateGridHTTPClient = prevBase, prevHTTP }()
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("expected unknown account error")
	}
}
func TestRejectInvalidResponseAndMissingNumbers(t *testing.T) {
	cfg := testConfig()
	cfg["remote_id"] = "12345"
	prevBase, prevHTTP := stateGridAPIBase, stateGridHTTPClient
	defer func() { stateGridAPIBase, stateGridHTTPClient = prevBase, prevHTTP }()
	for _, tc := range []struct{ name, body string }{{"business error", `{"code":"1","data":{"srvrt":{"resultCode":"0100","resultMessage":"denied"}}}`}, {"missing number", `{"code":"1","data":{"list":[{"consType":"x"}]}}`}} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == accountsPath {
					io.WriteString(w, `{"code":"1","data":{"bizrt":{"powerUserList":[{"consNo":"12345","proNo":"11","orgNo":"11001"}]}}}`)
					return
				}
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			stateGridAPIBase = srv.URL
			stateGridHTTPClient = srv.Client()
			if _, err := Collect(context.Background(), cfg); err == nil {
				t.Fatal("expected response validation error")
			}
		})
	}
}
func TestSM4CBCRejectsInvalidCiphertext(t *testing.T) {
	if _, err := sm4Decrypt("0123456789abcdef0123456789abcdef", []byte("short")); err == nil {
		t.Fatal("expected invalid ciphertext length error")
	}
}

func decodeB64(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }
func TestSchemaHasRequiredCredentialFields(t *testing.T) {
	b, _ := json.Marshal(Schema())
	s := string(b)
	for _, field := range []string{"source_id", "key_code", "token", "access_token", "user_info"} {
		if !strings.Contains(s, field) {
			t.Fatalf("missing schema field %q", field)
		}
	}
}
