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

package http

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/megaease/easeprobe/global"
	"github.com/megaease/easeprobe/monkey"
	"github.com/megaease/easeprobe/probe"
	"github.com/megaease/easeprobe/report"
	"github.com/stretchr/testify/assert"
	"gopkg.in/yaml.v3"
)

func assertError(t *testing.T, err error, msg string) {
	t.Helper()
	assert.Error(t, err)
	assert.Equal(t, msg, err.Error())
}

func TestHTTPJSONNotification(t *testing.T) {
	result := probe.Result{Name: "example", Message: "first\nsecond"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.JSONEq(t, report.ToJSON(result), string(body))
	}))
	defer server.Close()

	conf := NotifyConfig{URL: server.URL, SuccessStatus: http.StatusOK}
	assert.NoError(t, yaml.Unmarshal([]byte("format: json\n"), &conf))
	assert.NoError(t, conf.Config(global.NotifySettings{}))
	assert.Equal(t, report.JSON, conf.NotifyFormat)
	conf.Notify(result)
}

func TestHTTPNotify(t *testing.T) {
	conf := &NotifyConfig{
		URL:           "http://example.com/notify",
		SuccessStatus: 200,
		Headers: []Header{
			{Name: "Content-Type", Value: "application/json"},
		},
	}
	conf.NotifyName = "dummy"
	err := conf.Config(global.NotifySettings{})
	assert.NoError(t, err)
	assert.Equal(t, "http", conf.Kind())
	assert.Equal(t, report.Markdown, conf.NotifyFormat)
	assert.Equal(t, "application/json", conf.Headers[0].Value)

	var client http.Client
	monkey.PatchInstanceMethod(reflect.TypeOf(&client), "Do", func(_ *http.Client, req *http.Request) (*http.Response, error) {
		r := io.NopCloser(strings.NewReader(`ok`))
		return &http.Response{
			StatusCode: 200,
			Body:       r,
		}, nil
	})
	err = conf.SendHTTP("title", "message")
	assert.NoError(t, err)

	monkey.PatchInstanceMethod(reflect.TypeOf(&client), "Do", func(_ *http.Client, req *http.Request) (*http.Response, error) {
		r := io.NopCloser(strings.NewReader(`error`))
		return &http.Response{
			StatusCode: 500,
			Body:       r,
		}, nil
	})
	err = conf.SendHTTP("title", "message")
	assertError(t, err, "Error response from HTTP - code [500] - msg [error]")

	monkey.Patch(io.ReadAll, func(_ io.Reader) ([]byte, error) {
		return nil, errors.New("read error")
	})
	err = conf.SendHTTP("title", "message")
	assertError(t, err, "read error")

	monkey.PatchInstanceMethod(reflect.TypeOf(&client), "Do", func(_ *http.Client, req *http.Request) (*http.Response, error) {
		return nil, errors.New("http do error")
	})
	err = conf.SendHTTP("title", "message")
	assertError(t, err, "http do error")

	monkey.Patch(http.NewRequest, func(method string, url string, body io.Reader) (*http.Request, error) {
		return nil, errors.New("new request error")
	})
	err = conf.SendHTTP("title", "message")
	assertError(t, err, "new request error")

	monkey.UnpatchAll()
}
