// SPDX-License-Identifier: AGPL-3.0-only

package vikunja

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

const responseLimit = 16 << 20

type Client struct {
	base  *url.URL
	token string
	http  *http.Client
}

func HTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return &http.Client{
		Transport: transport,
		Timeout:   12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func New(base *url.URL, token string, httpClient *http.Client) *Client {
	return &Client{base: base.JoinPath("api", "v2"), token: token, http: httpClient}
}

type APIError struct {
	Status int
	Code   int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Vikunja API status %d (code %d)", e.Status, e.Code)
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, body, out any, expected int) error {
	endpoint := c.base.JoinPath(path)
	endpoint.RawQuery = query.Encode()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return errors.New("encode Vikunja request")
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), reader)
	if err != nil {
		return errors.New("construct Vikunja request")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json, application/problem+json")
	if body != nil {
		contentType := "application/json"
		if method == http.MethodPatch {
			contentType = "application/merge-patch+json"
		}
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
			return context.DeadlineExceeded
		}
		return errors.New("contact Vikunja API")
	}
	defer res.Body.Close()
	if res.StatusCode != expected {
		var problem struct{ Code int }
		_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&problem)
		return &APIError{Status: res.StatusCode, Code: problem.Code}
	}
	if out != nil {
		data, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
		if err != nil || len(data) > responseLimit || json.Unmarshal(data, out) != nil {
			return errors.New("read Vikunja API response")
		}
	}
	return nil
}
