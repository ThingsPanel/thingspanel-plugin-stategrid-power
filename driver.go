// Copyright (C) 2026 Feiyu
// SPDX-License-Identifier: GPL-3.0-only
// Modified for ThingsPanel by ThingsPanel contributors, 2026-12-27.
package main

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/emmansun/gmsm/sm2"
	"github.com/emmansun/gmsm/sm3"
	"github.com/emmansun/gmsm/sm4"
)

const stateGridAPI = "https://www.95598.cn/api"

var stateGridAPIBase = stateGridAPI

const stateGridAppKey = "0329843199564c55809c77959792b558"
const defaultPublicKey = "04461932EDC916BFEF2EA324056296214E8281FDF9F962C82E28D59C7B98BB5ED479801B8AB8F86E933B73A136A431D40E0FF769A7209E63E67C8B9326F277A058"
const accountsPath = "/osg-open-uc0001/member/c9/f02"
const balancePath = "/osg-open-bc0001/member/c05/f01"

type sgSession struct {
	KeyCode        string         `json:"key_code"`
	Token          string         `json:"token"`
	AccessToken    string         `json:"access_token"`
	AccessDeadline int64          `json:"access_deadline"`
	UserInfo       map[string]any `json:"user_info"`
	PublicKey      string         `json:"public_key,omitempty"`
}
type sgUser struct{ ID, ConsNo, ConsNoDst, ProNo, OrgNo, ConsType, SceneType, Name string }

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "网上国网只读会话", "required": []string{"source_id", "key_code", "token", "access_token", "access_deadline", "user_info"},
		"properties": map[string]any{
			"source_id":       map[string]any{"type": "string", "title": "接入点唯一编号"},
			"key_code":        map[string]any{"type": "string", "title": "国网 keyCode", "format": "password"},
			"token":           map[string]any{"type": "string", "title": "已授权会话 token", "format": "password"},
			"access_token":    map[string]any{"type": "string", "title": "Bearer 访问令牌", "format": "password"},
			"access_deadline": map[string]any{"type": "integer", "title": "访问令牌有效截止时间（Unix 秒）"},
			"user_info":       map[string]any{"type": "object", "title": "登录会话 userInfo"},
			"public_key":      map[string]any{"type": "string", "title": "服务端 SM2 公钥（可选）"},
		},
	}
}

type sgClient struct {
	base string
	http *http.Client
}

var stateGridHTTPClient = &http.Client{Timeout: 20 * time.Second}

func newSGClient() sgClient {
	return sgClient{base: stateGridAPIBase, http: stateGridHTTPClient}
}
func (c sgClient) endpoint() string { return strings.TrimRight(c.base, "/") }
func sessionFrom(cfg map[string]any) (sgSession, error) {
	b, e := json.Marshal(cfg)
	if e != nil {
		return sgSession{}, e
	}
	var s sgSession
	if e = json.Unmarshal(b, &s); e != nil {
		return s, fmt.Errorf("会话配置无效")
	}
	if s.KeyCode == "" || s.Token == "" || s.AccessToken == "" || s.AccessDeadline <= time.Now().Unix() {
		return s, errors.New("已授权会话不完整或访问令牌已过期，请从官方会话导入新令牌")
	}
	if s.UserInfo == nil {
		return s, errors.New("会话缺少 user_info")
	}
	if s.PublicKey == "" {
		s.PublicKey = defaultPublicKey
	}
	return s, nil
}
func userID(s sgSession) string {
	for _, k := range []string{"userId", "userID"} {
		if v, ok := s.UserInfo[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
func text(m map[string]any, k string) string { v, _ := m[k].(string); return strings.TrimSpace(v) }
func object(v any) map[string]any            { m, _ := v.(map[string]any); return m }
func parseUsers(root map[string]any) []sgUser {
	data := object(root["data"])
	biz := object(data["bizrt"])
	rows, _ := biz["powerUserList"].([]any)
	if rows == nil {
		rows, _ = data["powerUserList"].([]any)
	}
	out := []sgUser{}
	seen := map[string]bool{}
	for _, raw := range rows {
		m := object(raw)
		cons := text(m, "consNo")
		dst := text(m, "consNo_dst")
		if dst == "" {
			dst = cons
		}
		if cons == "" {
			cons = dst
		}
		if cons == "" || text(m, "elecTypeCode") == "05" {
			continue
		}
		id := dst
		if id == "" {
			id = cons
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		pro := text(m, "proNo")
		if pro == "" {
			pro = text(m, "provinceId")
		}
		ct := text(m, "constType")
		if ct == "" {
			ct = text(m, "consType")
		}
		if ct == "" {
			ct = "01"
		}
		scene := text(m, "consSortCode")
		if scene == "" {
			scene = text(m, "elecTypeCode")
		}
		name := text(m, "newConsName_dst")
		if name == "" {
			name = text(m, "consName_dst")
		}
		if name == "" {
			name = text(m, "consName")
		}
		out = append(out, sgUser{ID: id, ConsNo: cons, ConsNoDst: dst, ProNo: pro, OrgNo: text(m, "orgNo"), ConsType: ct, SceneType: scene, Name: name})
	}
	return out
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	s, e := sessionFrom(cfg)
	if e != nil {
		return nil, e
	}
	if userID(s) == "" {
		return nil, errors.New("会话 user_info 缺少 userId")
	}
	root, e := newSGClient().call(ctx, s, accountsPath, map[string]any{"serviceCode": "01010049", "source": "0902", "target": "-1", "uscInfo": map[string]any{"member": "0902", "devciceIp": "", "devciceId": "", "tenant": "state_grid"}, "quInfo": map[string]any{"userId": userID(s)}, "token": s.Token})
	if e != nil {
		return nil, e
	}
	users := parseUsers(root)
	out := make([]Device, 0, len(users))
	for _, u := range users {
		name := u.Name
		if name == "" {
			name = "网上国网户号 " + u.ID
		}
		out = append(out, Device{ID: u.ID, Name: name, Description: "国家电网 95598 电力户号，只读余额与欠费"})
	}
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	s, e := sessionFrom(cfg)
	if e != nil {
		return nil, e
	}
	remote := text(cfg, "remote_id")
	if remote == "" {
		return nil, errors.New("缺少 remote_id")
	}
	root, e := newSGClient().call(ctx, s, accountsPath, map[string]any{"serviceCode": "01010049", "source": "0902", "target": "-1", "uscInfo": map[string]any{"member": "0902", "devciceIp": "", "devciceId": "", "tenant": "state_grid"}, "quInfo": map[string]any{"userId": userID(s)}, "token": s.Token})
	if e != nil {
		return nil, e
	}
	var user *sgUser
	for _, u := range parseUsers(root) {
		if u.ID == remote || u.ConsNo == remote {
			v := u
			user = &v
			break
		}
	}
	if user == nil {
		return nil, errors.New("当前会话下未发现配置的户号")
	}
	if user.ProNo == "" || user.OrgNo == "" {
		return nil, errors.New("户号响应缺少省份或供电单位标识，不能安全查询")
	}
	payload := map[string]any{"data": map[string]any{"srvCode": "", "serialNo": "", "channelCode": "0902", "funcCode": "WEBA1007200", "acctId": userID(s), "userName": firstText(s.UserInfo, "loginAccount", "nickname"), "promotType": "1", "promotCode": "1", "userAccountId": userID(s), "list": []any{map[string]any{"consNoSrc": user.ConsNoDst, "proCode": user.ProNo, "sceneType": user.SceneType, "consNo": user.ConsNo, "orgNo": user.OrgNo}}}, "serviceCode": "0101143", "source": "SGAPP", "target": user.ProNo}
	result, e := newSGClient().call(ctx, s, balancePath, payload)
	if e != nil {
		return nil, e
	}
	data := object(result["data"])
	rawList, _ := data["list"].([]any)
	if len(rawList) == 0 {
		return nil, errors.New("余额接口未返回户号数据")
	}
	row := object(rawList[0])
	bal, bok := number(row["accountBalance"])
	sum, sok := number(row["sumMoney"])
	consType := text(row, "consType")
	isMent := text(row, "isMent")
	if !bok && sok {
		if consType == "1" {
			bal, bok = sum, true
		} else if consType == "0" && isMent != "1" {
			bal, bok = -math.Abs(sum), true
		}
	}
	if !bok && consType == "0" && isMent == "1" {
		bal, bok = 0, true
	}
	arrears, aok := number(row["historyOwe"])
	if !bok && !aok {
		return nil, errors.New("余额接口响应没有可解析的数值")
	}
	out := map[string]any{}
	if bok {
		out["balance_yuan"] = bal
	}
	if aok {
		out["arrears_yuan"] = arrears
	}
	return map[string]map[string]any{remote: out}, nil
}
func firstText(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n, true
		}
	case json.Number:
		f, e := n.Float64()
		return f, e == nil
	case string:
		s := strings.ReplaceAll(strings.TrimSpace(n), ",", "")
		f, e := strconv.ParseFloat(s, 64)
		return f, e == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
	}
	return 0, false
}
func halfHead(s string) string {
	if s == "" {
		return ""
	}
	return s[:len(s)/2]
}
func half(s string) string {
	if s == "" {
		return ""
	}
	return s[len(s)/2:]
}
func (c sgClient) call(ctx context.Context, s sgSession, path string, payload any) (map[string]any, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, errors.New("invalid API path")
	}
	keyb := make([]byte, 16)
	if _, e := rand.Read(keyb); e != nil {
		return nil, e
	}
	key := hex.EncodeToString(keyb)
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	inner := map[string]any{"_access_token": half(s.AccessToken), "_t": half(s.Token), "_data": payload, "timestamp": ts}
	plain, _ := json.Marshal(inner)
	cipherText, e := sm4Encrypt(key, plain)
	if e != nil {
		return nil, e
	}
	pubBytes, e := hex.DecodeString(s.PublicKey)
	if e != nil {
		return nil, errors.New("SM2 公钥格式错误")
	}
	pub, e := sm2.NewPublicKey(pubBytes)
	if e != nil {
		return nil, errors.New("SM2 公钥无效")
	}
	wrapped, e := sm2.Encrypt(rand.Reader, pub, []byte(hex.EncodeToString([]byte(key))), nil)
	if e != nil {
		return nil, e
	}
	body, _ := json.Marshal(map[string]any{"data": cipherText + sm3hex(cipherText+ts), "skey": hex.EncodeToString(wrapped), "timestamp": ts})
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint()+path, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	h := req.Header
	h.Set("Accept", "application/json;charset=UTF-8")
	h.Set("Content-Type", "application/json;charset=UTF-8")
	h.Set("version", "1.0")
	h.Set("source", "0901")
	h.Set("timestamp", ts)
	h.Set("wsgwType", "web")
	h.Set("appKey", stateGridAppKey)
	h.Set("keyCode", s.KeyCode)
	h.Set("Authorization", "Bearer "+halfHead(s.AccessToken))
	h.Set("t", halfHead(s.Token))
	resp, e := c.http.Do(req)
	if e != nil {
		return nil, fmt.Errorf("国网请求失败：%w", e)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, fmt.Errorf("国网会话无效（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("国网接口 HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e != nil {
		return nil, e
	}
	var root map[string]any
	if e = json.Unmarshal(b, &root); e != nil {
		return nil, errors.New("国网响应不是有效 JSON")
	}
	blob, _ := root["encryptData"].(string)
	if blob == "" {
		if v, ok := root["data"].(string); ok {
			blob = v
		}
	}
	if blob != "" {
		decoded, e := base64.StdEncoding.DecodeString(blob)
		if e != nil {
			return nil, errors.New("国网响应密文无效")
		}
		clear, e := sm4Decrypt(key, decoded)
		if e != nil {
			return nil, errors.New("国网响应解密失败")
		}
		if e = json.Unmarshal(clear, &root); e != nil {
			return nil, errors.New("国网解密响应不是 JSON")
		}
	}
	code := text(root, "code")
	data := object(root["data"])
	srv := object(data["srvrt"])
	srvCode := text(srv, "resultCode")
	if code != "1" && code != "0000" && code != "000000" {
		return nil, fmt.Errorf("国网返回错误 code=%s", code)
	}
	if srvCode != "" && srvCode != "0000" && srvCode != "0" {
		return nil, fmt.Errorf("国网业务返回错误 code=%s", srvCode)
	}
	return root, nil
}
func sm3hex(s string) string { h := sm3.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
func sm4Key(keyText string) ([]byte, []byte) {
	b := []byte(keyText)
	key := make([]byte, 16)
	copy(key, b)
	iv := make([]byte, 16)
	head := min(8, len(b))
	copy(iv[:head], b[:head])
	tail := min(8, len(b))
	if tail > 0 {
		copy(iv[16-tail:], b[len(b)-tail:])
	}
	return key, iv
}
func sm4Encrypt(key string, plain []byte) (string, error) {
	k, iv := sm4Key(key)
	block, e := sm4.NewCipher(k)
	if e != nil {
		return "", e
	}
	pad := block.BlockSize() - len(plain)%block.BlockSize()
	src := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	dst := make([]byte, len(src))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(dst, src)
	return base64.StdEncoding.EncodeToString(dst), nil
}
func sm4Decrypt(key string, src []byte) ([]byte, error) {
	k, iv := sm4Key(key)
	block, e := sm4.NewCipher(k)
	if e != nil {
		return nil, e
	}
	if len(src) == 0 || len(src)%block.BlockSize() != 0 {
		return nil, errors.New("invalid ciphertext length")
	}
	dst := make([]byte, len(src))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(dst, src)
	pad := int(dst[len(dst)-1])
	if pad < 1 || pad > block.BlockSize() || len(dst) < pad {
		return nil, errors.New("invalid PKCS7 padding")
	}
	bad := 0
	for _, v := range dst[len(dst)-pad:] {
		bad |= subtle.ConstantTimeByteEq(v, byte(pad)) ^ 1
	}
	if bad != 0 {
		return nil, errors.New("invalid PKCS7 padding")
	}
	return dst[:len(dst)-pad], nil
}
