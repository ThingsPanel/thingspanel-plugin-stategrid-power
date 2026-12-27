//go:build tpsim

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSimulationIsolation(t *testing.T) {
	for _, url := range []string{"", "https://www.95598.cn/api", "http://example.com:19598", "http://127.0.0.1@example.org:80"} {
		t.Setenv("TP_STATEGRID_TEST_API_BASE", url)
		if _, e := apiBase(); e == nil {
			t.Fatal("unexpected external or default endpoint")
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case accountsPath:
			fmt.Fprint(w, `{"code":"1","data":{"bizrt":{"powerUserList":[{"consNo":"SIM-95598-001","proNo":"11","orgNo":"fake","elecTypeCode":"01"}]}}}`)
		case balancePath:
			fmt.Fprint(w, `{"code":"1","data":{"list":[{"accountBalance":"26.40","historyOwe":"0"}]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("TP_STATEGRID_TEST_API_BASE", srv.URL)
	cfg := fixtureConfig(t)
	data, e := Collect(context.Background(), cfg)
	if e != nil || data["SIM-95598-001"]["balance_yuan"] != 26.4 || data["SIM-95598-001"]["arrears_yuan"] != 0.0 {
		t.Fatal("local simulation", e)
	}
}
