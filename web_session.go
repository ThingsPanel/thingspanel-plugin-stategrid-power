// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/emmansun/gmsm/padding"
	"github.com/emmansun/gmsm/sm2"
	"github.com/emmansun/gmsm/sm3"
	"github.com/emmansun/gmsm/sm4"
)

const webPublicKey = "04461932EDC916BFEF2EA324056296214E8281FDF9F962C82E28D59C7B98BB5ED479801B8AB8F86E933B73A136A431D40E0FF769A7209E63E67C8B9326F277A058"
const maxResponse = 2 << 20

var badReply = errors.New("网上国网响应无效")
var pkcs = padding.NewPKCS7Padding(16)

func seal(pub string, body object) ([]byte, cipher.Block, []byte, error) {
	if pub == "" {
		pub = webPublicKey
	}
	if len(pub) == 128 {
		pub = "04" + pub
	}
	raw, err := hex.DecodeString(pub)
	if err != nil {
		return nil, nil, nil, errors.New("公钥格式错误")
	}
	key, err := sm2.NewPublicKey(raw)
	if err != nil {
		return nil, nil, nil, errors.New("公钥无效")
	}
	var seed [16]byte
	if _, err = rand.Read(seed[:]); err != nil {
		return nil, nil, nil, err
	}
	session := hex.EncodeToString(seed[:])
	block, err := sm4.NewCipher([]byte(session[:16]))
	if err != nil {
		return nil, nil, nil, err
	}
	iv := []byte(session[:8] + session[24:])
	wrapped, err := sm2.Encrypt(rand.Reader, key, []byte(hex.EncodeToString([]byte(session))), nil)
	if err != nil {
		return nil, nil, nil, err
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, nil, nil, err
	}
	padded := pkcs.Pad(payload)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(padded, padded)
	blob := base64.StdEncoding.EncodeToString(padded)
	stamp := value(body, "timestamp")
	digest := sm3.Sum([]byte(blob + stamp))
	wire, err := json.Marshal(object{"timestamp": stamp, "skey": hex.EncodeToString(wrapped), "data": blob + hex.EncodeToString(digest[:])})
	return wire, block, iv, err
}

func validCode(s string) bool { return s == "1" || s == "0000" || s == "000000" }
func parseResponse(raw []byte, block cipher.Block, iv []byte) (object, error) {
	var reply object
	for depth := 0; depth < 2; depth++ {
		reply = nil
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&reply) != nil || reply == nil || dec.Decode(new(any)) != io.EOF {
			return nil, badReply
		}
		if _, exists := reply["code"]; exists && !validCode(field(reply, "code")) {
			return nil, badReply
		}
		encoded, encrypted := reply["encryptData"].(string)
		if _, has := reply["encryptData"]; has && !encrypted {
			return nil, badReply
		}
		if !encrypted {
			encoded, encrypted = reply["data"].(string)
		}
		if !encrypted {
			break
		}
		if depth != 0 {
			return nil, badReply
		}
		buf, e := base64.StdEncoding.DecodeString(encoded)
		if e != nil || len(buf) == 0 || len(buf)%16 != 0 {
			return nil, badReply
		}
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(buf, buf)
		raw, e = pkcs.Unpad(buf)
		if e != nil {
			return nil, badReply
		}
	}
	if !validCode(field(reply, "code")) {
		return nil, badReply
	}
	data, ok := reply["data"].(object)
	if !ok {
		return nil, badReply
	}
	for _, part := range []object{reply, data} {
		if srv, present := part["srvrt"]; present {
			status, ok := srv.(object)
			if !ok || !validCode(field(status, "resultCode")) {
				return nil, badReply
			}
		}
	}
	if biz, ok := data["bizrt"].(object); ok {
		return biz, nil
	}
	return data, nil
}
func request(ctx context.Context, cfg object, path string, input object) (object, error) {
	base, err := apiBase()
	if err != nil {
		return nil, err
	}
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	bearer, token := value(cfg, "access_token"), value(cfg, "token")
	body, block, iv, err := seal(value(cfg, "public_key"), object{"_data": input, "timestamp": stamp, "_access_token": bearer[len(bearer)/2:], "_t": token[len(token)/2:]})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, v := range map[string]string{"Content-Type": "application/json;charset=UTF-8", "Accept": "application/json;charset=UTF-8", "appKey": "0329843199564c55809c77959792b558", "version": "1.0", "wsgwType": "web", "source": "0901", "keyCode": value(cfg, "key_code"), "timestamp": stamp, "Authorization": "Bearer " + bearer[:len(bearer)/2], "t": token[:len(token)/2]} {
		req.Header.Set(name, v)
	}
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("网上国网请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, badReply
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse {
		return nil, badReply
	}
	return parseResponse(raw, block, iv)
}
