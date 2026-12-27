// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"crypto/cipher"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/emmansun/gmsm/sm2"
	"github.com/emmansun/gmsm/sm3"
	"github.com/emmansun/gmsm/sm4"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fixtureConfig(t *testing.T) object {
	raw, e := os.ReadFile("live/case.json")
	if e != nil {
		t.Fatal(e)
	}
	var c struct {
		Config object
		Remote string `json:"remote_id"`
	}
	if json.Unmarshal(raw, &c) != nil {
		t.Fatal("invalid case")
	}
	c.Config["remote_id"] = c.Remote
	return c.Config
}
func TestSessionContract(t *testing.T) {
	t.Setenv("TP_STATEGRID_TEST_API_BASE", "http://127.0.0.1:19598")
	cfg := fixtureConfig(t)
	key, e := sm2.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	cfg["public_key"] = hex.EncodeToString(elliptic.Marshal(key.Curve, key.X, key.Y))
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	calls := 0
	answer := `{"code":"1","data":{"list":[{"accountBalance":"26.40","historyOwe":0}]}}`
	http.DefaultTransport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer sim-authorize" || r.Header.Get("t") != "sim-authorized" || r.Header.Get("keyCode") != "sim-key-code" {
			t.Fatal("headers")
		}
		var msg map[string]string
		if json.NewDecoder(r.Body).Decode(&msg) != nil {
			t.Fatal("wire")
		}
		wrapped, _ := hex.DecodeString(msg["skey"])
		raw, e := key.Decrypt(rand.Reader, wrapped, nil)
		if e != nil {
			t.Fatal("SM2")
		}
		session, e := hex.DecodeString(string(raw))
		if e != nil || len(session) != 32 {
			t.Fatal("session")
		}
		b, _ := sm4.NewCipher(session[:16])
		iv := append(append([]byte{}, session[:8]...), session[24:]...)
		blob := msg["data"]
		if len(blob) < 64 {
			t.Fatal("digest absent")
		}
		n := len(blob) - 64
		if fmt.Sprintf("%x", sm3.Sum([]byte(blob[:n]+msg["timestamp"]))) != blob[n:] {
			t.Fatal("SM3")
		}
		ciphertext, e := base64.StdEncoding.DecodeString(blob[:n])
		if e != nil {
			t.Fatal("base64")
		}
		cipher.NewCBCDecrypter(b, iv).CryptBlocks(ciphertext, ciphertext)
		decoded, e := pkcs.Unpad(ciphertext)
		var frame object
		if e != nil || json.Unmarshal(decoded, &frame) != nil || frame["timestamp"] != r.Header.Get("timestamp") || frame["timestamp"] != msg["timestamp"] || frame["_t"] != "-session-token" || frame["_access_token"] != "d-bearer-token" {
			t.Fatal("frame")
		}
		data := frame["_data"].(object)
		body := answer
		switch strings.TrimPrefix(r.URL.Path, "/api") {
		case accountsPath:
			if data["serviceCode"] != "01010049" || data["quInfo"].(object)["userId"] != "sim-user" || data["token"] != cfg["token"] {
				t.Fatal("discovery")
			}
			body = `{"code":"1","data":{"bizrt":{"powerUserList":[{"consNo":"BAD","elecTypeCode":"05"},{"consNo":"raw","consNo_dst":"SIM-95598-001","proNo":"11","orgNo":"AO","elecTypeCode":"01","newConsName_dst":"模拟家庭"}]}}}`
		case balancePath:
			item := data["data"].(object)["list"].([]any)[0].(object)
			if item["consNo"] != "raw" || item["consNoSrc"] != cfg["remote_id"] || item["orgNo"] != "AO" || data["target"] != "11" || data["serviceCode"] != "0101143" {
				t.Fatal("meter")
			}
		default:
			t.Fatal("path")
		}
		reply := pkcs.Pad([]byte(body))
		cipher.NewCBCEncrypter(b, iv).CryptBlocks(reply, reply)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(marshal(object{"encryptData": base64.StdEncoding.EncodeToString(reply)})))}, nil
	})
	devices, e := Discover(context.Background(), cfg)
	if e != nil || len(devices) != 1 || devices[0].ID != cfg["remote_id"] || devices[0].Name != "模拟家庭" {
		t.Fatal("discovery result", e)
	}
	read := func() (object, error) {
		m, e := Collect(context.Background(), cfg)
		return m[value(cfg, "remote_id")], e
	}
	v, e := read()
	if e != nil || v["balance_yuan"] != 26.4 || v["arrears_yuan"] != float64(0) {
		t.Fatal("amounts", e)
	}
	answer = `{"code":"1","data":{"list":[{"historyOwe":"0.00"}]}}`
	v, e = read()
	if e != nil || len(v) != 1 || v["arrears_yuan"] != float64(0) {
		t.Fatal("missing amount")
	}
	for _, bad := range []string{`{"code":"0","data":{}}`, `{"code":"1","data":{"srvrt":{"resultCode":"999"},"list":[{"accountBalance":1}]}}`, `{"code":"1","data":{"list":[{"historyOwe":"NaN"}]}}`, `{"code":"1","data":{"list":[{}]}}`, `{"code":"1","data":{"list":[{"consType":"2","accountBalance":1}]}}`} {
		answer = bad
		if _, e = read(); e == nil {
			t.Fatal("invalid response accepted")
		}
	}
	cfg["remote_id"] = "unknown"
	before := calls
	if _, e = read(); e == nil || calls != before+1 {
		t.Fatal("unbound meter")
	}
	cfg["access_deadline"] = 1
	before = calls
	if _, e = read(); e == nil || calls != before {
		t.Fatal("expired session")
	}
}
func TestWebKeyAndMalformedResponses(t *testing.T) {
	_, b, iv, e := seal("", object{"timestamp": "1"})
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{`{"encryptData":"Zg=="}`, `{"encryptData":"?"}`, `{"code":"1","data":{}}{}`, `{"data":{}}`} {
		if _, e := parseResponse([]byte(s), b, iv); e == nil {
			t.Fatal("invalid reply")
		}
	}
}
