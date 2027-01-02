/*
 * Copyright (c) 2022, MegaEase
 * All rights reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package farazsms

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/megaease/easeprobe/notify/sms/conf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func testProvider() *FarazSMS {
	return New(conf.Options{
		Key:    " test-key ",
		Mobile: "09120000000, +989120000002, ۰۹۱۲۰۰۰۰۰۰۳",
	})
}

func TestNotify(t *testing.T) {
	p := testProvider()
	calls := 0
	p.transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "https://api.farazsms.com/ws/v1/sms/simple", req.URL.String())
		assert.Equal(t, "test-key", req.Header.Get("Api-Key"))
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(t, map[string]interface{}{
			"line_number":   "3000505",
			"text":          "Server is down",
			"recipients":    []interface{}{"09120000000", "09120000002", "09120000003"},
			"number_format": "english",
		}, body)
		return response(http.StatusOK, "{\"status\":\"success\",\"data\":{\"id\":1}}"), nil
	})
	require.NoError(t, p.Notify("Alert", "Server is down"))
	assert.Equal(t, 1, calls)
}

func TestNotifyCustomSettings(t *testing.T) {
	p := testProvider()
	p.From = "90008361"
	p.NumberFormat = "persian"
	p.Sign = "[Ops] "
	p.transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(t, "90008361", body["line_number"])
		assert.Equal(t, "persian", body["number_format"])
		assert.Equal(t, "[Ops] Server is up", body["text"])
		return response(http.StatusOK, "{\"status\":\"success\"}"), nil
	})
	require.NoError(t, p.Notify("Alert", "Server is up"))
}

func TestNotifyFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"unauthorized", 401, "{\"status\":\"error\",\"message\":\"bad test-key\"}"},
		{"api error", 200, "{\"status\":\"error\",\"message\":\"insufficient credit\"}"},
		{"invalid json", 200, "not json"},
		{"redirect", 302, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testProvider()
			p.transport = roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				r := response(tc.status, tc.body)
				if tc.status == 302 {
					r.Header = http.Header{"Location": []string{"https://example.com/"}}
				}
				return r, nil
			})
			err := p.Notify("Alert", "Server is down")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Faraz SMS request failed")
			assert.NotContains(t, err.Error(), "test-key")
		})
	}
	p := testProvider()
	p.transport = roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, errors.New("network error")
	})
	require.ErrorContains(t, p.Notify("Alert", "Server is down"), "network error")
}

func TestNotifyValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*FarazSMS)
		text   string
	}{
		{"missing key", func(p *FarazSMS) { p.Key = "" }, "alert"},
		{"missing recipient", func(p *FarazSMS) { p.Mobile = "" }, "alert"},
		{"invalid recipient", func(p *FarazSMS) { p.Mobile = "+14155550100" }, "alert"},
		{"invalid format", func(p *FarazSMS) { p.NumberFormat = "unknown" }, "alert"},
		{"empty message", func(_ *FarazSMS) {}, " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testProvider()
			tc.change(p)
			p.transport = roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				t.Fatal("unexpected HTTP request")
				return nil, nil
			})
			require.Error(t, p.Notify("Alert", tc.text))
		})
	}
}
