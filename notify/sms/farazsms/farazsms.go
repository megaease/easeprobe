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

// Package farazsms implements Faraz SMS notifications.
package farazsms

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/megaease/easeprobe/notify/sms/conf"
)

const (
	simpleURL   = "https://api.farazsms.com/ws/v1/sms/simple"
	defaultLine = "3000505"
)

var mobilePattern = regexp.MustCompile("^09[0-9]{9}$")

// FarazSMS is the Faraz SMS provider.
type FarazSMS struct {
	conf.Options `yaml:",inline"`
	transport    http.RoundTripper
}

// New creates a Faraz SMS provider.
func New(opt conf.Options) *FarazSMS {
	return &FarazSMS{Options: opt}
}

func normalizePhone(phone string) (string, error) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(phone) {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + r - '۰')
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + r - '٠')
		case r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '(' || r == ')' || r == '-':
			continue
		default:
			b.WriteRune(r)
		}
	}
	p := b.String()
	switch {
	case strings.HasPrefix(p, "+98"):
		p = "0" + p[3:]
	case strings.HasPrefix(p, "0098"):
		p = "0" + p[4:]
	case len(p) == 12 && strings.HasPrefix(p, "989"):
		p = "0" + p[2:]
	case len(p) == 10 && strings.HasPrefix(p, "9"):
		p = "0" + p
	}
	if !mobilePattern.MatchString(p) {
		return "", errors.New("Faraz SMS recipients must be Iranian mobile numbers (09XXXXXXXXX)")
	}
	return p, nil
}

// Notify sends the monitoring notification through Faraz SMS.
func (c FarazSMS) Notify(_, text string) error {
	key := strings.TrimSpace(c.Key)
	if key == "" {
		return errors.New("Faraz SMS API key is required")
	}
	recipients := make([]string, 0)
	seen := make(map[string]bool)
	for _, item := range strings.Split(c.Mobile, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		phone, err := normalizePhone(item)
		if err != nil {
			return err
		}
		if !seen[phone] {
			recipients = append(recipients, phone)
			seen[phone] = true
		}
	}
	if len(recipients) == 0 {
		return errors.New("at least one Faraz SMS recipient is required")
	}
	message := c.Sign + text
	if strings.TrimSpace(text) == "" {
		return errors.New("Faraz SMS message content cannot be empty")
	}
	line := strings.TrimSpace(c.From)
	if line == "" {
		line = defaultLine
	}
	format := c.NumberFormat
	if format == "" {
		format = "english"
	}
	if format != "english" && format != "persian" {
		return errors.New("Faraz SMS number format must be english or persian")
	}
	payload, err := json.Marshal(map[string]interface{}{
		"line_number":   line,
		"text":          message,
		"recipients":    recipients,
		"number_format": format,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, simpleURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Api-Key", key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: c.transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var result struct {
		Status  string      `json:"status"`
		Message interface{} `json:"message"`
	}
	decodeErr := json.Unmarshal(body, &result)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || decodeErr != nil || result.Status != "success" {
		detail := ""
		if result.Message != nil {
			detail = strings.ReplaceAll(fmt.Sprint(result.Message), key, "***")
		}
		if decodeErr != nil {
			detail = "invalid JSON response"
		}
		return fmt.Errorf("Faraz SMS request failed [%d]: %s", resp.StatusCode, detail)
	}
	return nil
}
