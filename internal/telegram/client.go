// SPDX-License-Identifier: AGPL-3.0-only

package telegram

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/proxy"
)

func HTTPClient(proxyURL *url.URL) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// One transport is shared by polling and every Bot API request.
	transport.Proxy = nil
	direct := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = direct.DialContext
	if proxyURL != nil {
		dialer, err := proxy.FromURL(proxyURL, direct)
		if err != nil {
			return nil, errors.New("could not configure Telegram SOCKS5 dialer")
		}
		contextDialer, ok := dialer.(proxy.ContextDialer)
		if !ok {
			return nil, errors.New("Telegram SOCKS5 dialer does not support cancellation")
		}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			return contextDialer.DialContext(ctx, network, address)
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}
