// SPDX-License-Identifier: AGPL-3.0-only

package telegram

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"time"

	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegoapi"
)

type UpdateSource interface {
	GetUpdates(context.Context, *telego.GetUpdatesParams) ([]telego.Update, error)
}

func Poll(ctx context.Context, source UpdateSource, handle func(context.Context, []telego.Update), log *slog.Logger, onContact func()) error {
	params := telego.GetUpdatesParams{Timeout: 30, Limit: 20, AllowedUpdates: []string{"message", "callback_query"}}
	backoff := time.Second
	var lastUpdate time.Time
	for ctx.Err() == nil {
		// Telegram may choose a new, non-sequential ID after a week without updates.
		if !lastUpdate.IsZero() && time.Since(lastUpdate) >= 6*24*time.Hour {
			params.Offset = 0
		}
		updates, err := source.GetUpdates(ctx, &params)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			attrs := ErrorAttrs(err)
			var apiErr *telegoapi.Error
			if errors.As(err, &apiErr) && (apiErr.ErrorCode == 401 || apiErr.ErrorCode == 404) {
				log.Error("Telegram rejected the bot token", attrs...)
				return errors.New("Telegram rejected BOT_TOKEN")
			}
			delay := backoff
			if apiErr != nil && apiErr.Parameters != nil && apiErr.Parameters.RetryAfter > 0 {
				delay = max(delay, time.Duration(apiErr.Parameters.RetryAfter)*time.Second)
			}
			log.Warn("Telegram polling failed", append(attrs, "retry_in", delay)...)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}

		backoff = time.Second
		if onContact != nil {
			onContact()
		}
		if len(updates) == 0 {
			continue
		}
		lastUpdate = time.Now()
		handle(ctx, updates)
		for _, update := range updates {
			params.Offset = max(params.Offset, update.UpdateID+1)
		}
	}
	return nil
}

// ErrorAttrs logs only classified data. Telego errors may contain token-bearing URLs.
func ErrorAttrs(err error) []any {
	var apiErr *telegoapi.Error
	var opErr *net.OpError
	switch {
	case errors.As(err, &apiErr):
		return []any{"kind", "api", "status", apiErr.ErrorCode}
	case errors.As(err, &opErr) && opErr.Op == "socks connect":
		return []any{"kind", "socks5_connection"}
	case errors.Is(err, context.DeadlineExceeded):
		return []any{"kind", "timeout"}
	case errors.Is(err, context.Canceled):
		return []any{"kind", "canceled"}
	default:
		return []any{"kind", "transport_or_response"}
	}
}
