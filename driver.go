// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const accountsPath = "/osg-open-uc0001/member/c9/f02"
const balancePath = "/osg-open-bc0001/member/c05/f01"

type object = map[string]any

func Schema() object {
	props := object{}
	for name, title := range map[string]string{"source_id": "接入点唯一编号", "key_code": "网页会话 keyCode", "token": "会话 token", "access_token": "访问令牌", "access_deadline": "访问令牌过期时间（Unix 秒）", "user_info": "授权用户信息 userInfo", "public_key": "服务端 SM2 公钥（可选）"} {
		p := object{"type": "string", "title": title}
		switch name {
		case "key_code", "token", "access_token":
			p["format"] = "password"
		case "user_info":
			p["type"] = "object"
		case "access_deadline":
			p["type"] = "integer"
		}
		props[name] = p
	}
	return object{"type": "object", "title": "网上国网授权会话", "properties": props, "required": []string{"source_id", "key_code", "token", "access_token", "access_deadline", "user_info"}}
}

func field(m object, names ...string) string {
	for _, n := range names {
		switch v := m[n].(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case json.Number, int, int64:
			return fmt.Sprint(v)
		}
	}
	return ""
}

type meter struct{ id, number, region, org, scene, label string }

func accounts(ctx context.Context, cfg object) ([]meter, error) {
	user, _ := cfg["user_info"].(object)
	id := field(user, "userId")
	deadline, err := strconv.ParseInt(field(cfg, "access_deadline"), 10, 64)
	if err != nil || deadline <= time.Now().Unix() {
		return nil, errors.New("请提供有效期内的网页会话")
	}
	if id == "" || value(cfg, "source_id") == "" || value(cfg, "key_code") == "" || len(value(cfg, "token")) < 2 || len(value(cfg, "access_token")) < 2 {
		return nil, errors.New("接入点或授权信息不完整")
	}
	result, err := request(ctx, cfg, accountsPath, object{
		"serviceCode": "01010049", "source": "0902", "target": "-1", "token": value(cfg, "token"),
		"quInfo": object{"userId": id}, "uscInfo": object{"member": "0902", "tenant": "state_grid", "devciceId": "", "devciceIp": ""}})
	if err != nil {
		return nil, err
	}
	rows, ok := result["powerUserList"].([]any)
	if !ok {
		return nil, errors.New("缺少户号列表")
	}
	var out []meter
	seen := map[string]bool{}
	for _, row := range rows {
		r, ok := row.(object)
		if !ok {
			return nil, errors.New("户号格式错误")
		}
		if kind := field(r, "consType", "constType"); kind != "" && kind != "1" || field(r, "elecTypeCode") == "05" {
			continue
		}
		key := field(r, "consNo_dst", "consNo")
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		name := field(r, "newConsName_dst", "consName_dst", "newConsName", "consName")
		if name == "" {
			name = "电力户号 " + key
		}
		out = append(out, meter{id: key, number: field(r, "consNo", "consNo_dst"), region: field(r, "proNo", "provinceId"), org: field(r, "orgNo"), scene: field(r, "consSortCode", "elecTypeCode"), label: name})
	}
	return out, nil
}

func Discover(ctx context.Context, cfg object) ([]Device, error) {
	ms, err := accounts(ctx, cfg)
	if err != nil {
		return nil, err
	}
	list := make([]Device, 0, len(ms))
	for _, m := range ms {
		list = append(list, Device{ID: m.id, Name: m.label, Description: "网上国网家庭户号余额和历史欠费"})
	}
	return list, nil
}

func Collect(ctx context.Context, cfg object) (map[string]object, error) {
	target := value(cfg, "remote_id")
	if target == "" {
		return nil, errors.New("请先绑定户号")
	}
	ms, err := accounts(ctx, cfg)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		if m.id != target {
			continue
		}
		if m.region == "" || m.org == "" || m.scene == "" {
			return nil, errors.New("户号缺少地区、机构或类型")
		}
		user := cfg["user_info"].(object)
		uid := field(user, "userId")
		ref := object{"consNo": m.number, "consNoSrc": m.id, "sceneType": m.scene, "orgNo": m.org, "proCode": m.region}
		details := object{"list": []object{ref}, "acctId": uid, "userAccountId": uid, "userName": field(user, "loginAccount", "nickname"), "channelCode": "0902", "funcCode": "WEBA1007200", "promotCode": "1", "promotType": "1", "srvCode": "", "serialNo": ""}
		result, err := request(ctx, cfg, balancePath, object{"serviceCode": "0101143", "source": "SGAPP", "target": m.region, "data": details})
		if err != nil {
			return nil, err
		}
		rows, _ := result["list"].([]any)
		if len(rows) != 1 {
			return nil, errors.New("未返回唯一户号的账务结果")
		}
		row, _ := rows[0].(object)
		if kind := field(row, "consType"); kind != "" && kind != "1" {
			return nil, errors.New("仅支持家庭户号")
		}
		if no := field(row, "consNo_dst", "consNo"); no != "" && no != m.id && no != m.number {
			return nil, errors.New("户号与绑定不符")
		}
		values := object{}
		for key, metric := range map[string]string{"accountBalance": "balance_yuan", "historyOwe": "arrears_yuan"} {
			if row[key] == nil || row[key] == "" {
				continue
			}
			num, e := strconv.ParseFloat(field(row, key), 64)
			if e != nil || math.IsNaN(num) || math.IsInf(num, 0) {
				return nil, errors.New("金额格式错误")
			}
			values[metric] = num
		}
		if len(values) == 0 {
			return nil, errors.New("未返回有效金额")
		}
		return map[string]object{m.id: values}, nil
	}
	return nil, errors.New("当前会话未授权该户号")
}
