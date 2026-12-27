//go:build tpsim

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
)

func apiBase() (string, error) {
	base := strings.TrimSuffix(os.Getenv("TP_STATEGRID_TEST_API_BASE"), "/")
	if base == "http://sim-stategrid-power:19598" {
		return base, nil
	}
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "http" || u.User != nil || !net.ParseIP(u.Hostname()).IsLoopback() || u.Port() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("请指定本地模拟器地址")
	}
	return base, nil
}
