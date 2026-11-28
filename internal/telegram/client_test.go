// SPDX-License-Identifier: AGPL-3.0-only

package telegram

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegoapi"
)

func TestTelegoTrafficThroughAuthenticatedSOCKS5(t *testing.T) {
	var mu sync.Mutex
	calls := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "/bot123:01234567890123456789012345678901234/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			t.Error("incorrect Bot API path")
		}
		method := strings.TrimPrefix(r.URL.Path, prefix)
		mu.Lock()
		calls[method]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch method {
		case "getUpdates":
			fmt.Fprint(w, `{"ok":true,"result":[{"update_id":33}]}`)
		case "sendMessage", "editMessageText":
			fmt.Fprint(w, `{"ok":true,"result":{"message_id":41,"chat":{"id":10,"type":"private"}}}`)
		case "answerCallbackQuery":
			fmt.Fprint(w, `{"ok":true,"result":true}`)
		default:
			t.Errorf("unexpected Bot API method %s", method)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	backend, _ := url.Parse(server.URL)
	proxyListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxyListener.Close()

	accepted := make(chan error, 1)
	go func() {
		conn, err := proxyListener.Accept()
		if err == nil {
			err = tunnel(conn, backend.Host)
		}
		accepted <- err
	}()
	proxyURL := &url.URL{Scheme: "socks5", Host: proxyListener.Addr().String(), User: url.UserPassword("test-user", "test-p@ss")}
	httpClient, err := HTTPClient(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	defer httpClient.CloseIdleConnections()
	tg, err := telego.NewBot("123:01234567890123456789012345678901234", telego.WithHTTPClient(httpClient),
		telego.WithAPIServer("http://telegram.test:"+backend.Port()), telego.WithDiscardLogger())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	log := slog.New(slog.DiscardHandler)
	var handled bool
	err = Poll(ctx, tg, func(ctx context.Context, batch []telego.Update) {
		handled = len(batch) == 1 && batch[0].UpdateID == 33
		chat := telego.ChatID{ID: 10}
		message, sendErr := tg.SendMessage(ctx, &telego.SendMessageParams{ChatID: chat, Text: "Hello"})
		if sendErr != nil {
			t.Errorf("sendMessage: %v", sendErr)
			cancel()
			return
		}
		_, editErr := tg.EditMessageText(ctx, &telego.EditMessageTextParams{ChatID: chat, MessageID: message.MessageID, Text: "Edited"})
		if editErr != nil {
			t.Errorf("editMessageText: %v", editErr)
		}
		if err := tg.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{CallbackQueryID: "test"}); err != nil {
			t.Errorf("answerCallbackQuery: %v", err)
		}
		cancel()
	}, log, nil)
	httpClient.CloseIdleConnections()
	if err != nil || !handled {
		t.Errorf("polling did not deliver the update: %v", err)
	}
	select {
	case err := <-accepted:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(3 * time.Second):
		t.Error("SOCKS test tunnel did not close")
	}
	if err := proxyListener.Close(); err != nil {
		t.Fatal(err)
	}

	// The destination is now reachable directly. A dead configured proxy must still fail.
	proxied, err := httpClient.Get(server.URL + "/bot123:01234567890123456789012345678901234/getUpdates")
	if proxied != nil {
		proxied.Body.Close()
	}
	if err == nil {
		t.Error("Telegram transport fell back to a direct connection")
	}
	mu.Lock()
	for _, method := range []string{"getUpdates", "sendMessage", "editMessageText", "answerCallbackQuery"} {
		if calls[method] != 1 {
			t.Errorf("%s received %d calls, expected one through the tunnel", method, calls[method])
		}
	}
	mu.Unlock()

	direct, err := HTTPClient(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer direct.CloseIdleConnections()
	response, err := direct.Get(server.URL + "/bot123:01234567890123456789012345678901234/getUpdates")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
}

func tunnel(conn net.Conn, backend string) error {
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	read := func(n int) ([]byte, error) {
		data := make([]byte, n)
		_, err := io.ReadFull(conn, data)
		return data, err
	}
	head, err := read(2)
	if err != nil || head[0] != 5 {
		return errors.New("expected SOCKS5 greeting")
	}
	methods, err := read(int(head[1]))
	if err != nil || !strings.ContainsRune(string(methods), 2) {
		return errors.New("SOCKS5 did not offer password authentication")
	}
	if _, err := conn.Write([]byte{5, 2}); err != nil {
		return err
	}
	auth, err := read(2)
	if err != nil || auth[0] != 1 {
		return errors.New("expected password authentication")
	}
	name, err := read(int(auth[1]))
	if err != nil || string(name) != "test-user" {
		return errors.New("incorrect SOCKS5 username")
	}
	size, err := read(1)
	if err != nil {
		return err
	}
	pass, err := read(int(size[0]))
	if err != nil || string(pass) != "test-p@ss" {
		return errors.New("incorrect SOCKS5 password")
	}
	if _, err := conn.Write([]byte{1, 0}); err != nil {
		return err
	}
	req, err := read(5)
	if err != nil || req[0] != 5 || req[1] != 1 || req[3] != 3 {
		return errors.New("expected a SOCKS5 CONNECT request with a proxy-resolved domain")
	}
	destination, err := read(int(req[4]) + 2)
	if err != nil {
		return err
	}
	last := len(destination) - 2
	_, port, _ := net.SplitHostPort(backend)
	if string(destination[:last]) != "telegram.test" || strconv.Itoa(int(binary.BigEndian.Uint16(destination[last:]))) != port {
		return errors.New("incorrect tunneled destination")
	}
	upstream, err := net.DialTimeout("tcp", backend, time.Second)
	if err != nil {
		return err
	}
	defer upstream.Close()
	if _, err := conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(upstream, conn)
		_ = upstream.(*net.TCPConn).CloseWrite()
		close(done)
	}()
	_, err = io.Copy(conn, upstream)
	<-done
	return err
}

type updateSourceFunc func(context.Context, *telego.GetUpdatesParams) ([]telego.Update, error)

func (f updateSourceFunc) GetUpdates(ctx context.Context, p *telego.GetUpdatesParams) ([]telego.Update, error) {
	return f(ctx, p)
}

func TestPollingRecoveryAndOffset(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	source := updateSourceFunc(func(ctx context.Context, p *telego.GetUpdatesParams) ([]telego.Update, error) {
		calls++
		switch calls {
		case 1:
			return nil, errors.New("temporary network failure")
		case 2:
			if p.Offset != 0 {
				t.Errorf("retry changed offset to %d", p.Offset)
			}
			return []telego.Update{{UpdateID: 41}, {UpdateID: 42}}, nil
		case 3:
			if p.Offset != 43 {
				t.Errorf("next offset is %d, expected 43", p.Offset)
			}
			cancel()
			return nil, ctx.Err()
		default:
			t.Error("unexpected polling request")
			cancel()
			return nil, ctx.Err()
		}
	})
	err := Poll(ctx, source, func(_ context.Context, batch []telego.Update) {
		if len(batch) != 2 {
			t.Errorf("handler got %d updates, expected two", len(batch))
		}
	}, slog.New(slog.DiscardHandler), nil)
	if err != nil || calls != 3 {
		t.Fatalf("polling did not recover and stop: %d calls, %v", calls, err)
	}

	rejected := updateSourceFunc(func(context.Context, *telego.GetUpdatesParams) ([]telego.Update, error) {
		return nil, &telegoapi.Error{ErrorCode: 401, Description: "sensitive details"}
	})
	err = Poll(t.Context(), rejected, nil, slog.New(slog.DiscardHandler), nil)
	if err == nil || strings.Contains(err.Error(), "sensitive") {
		t.Errorf("expected safe fatal authorization error, got %v", err)
	}
}
