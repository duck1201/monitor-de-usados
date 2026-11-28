// Package notify is the notifier contract. Discord (webhook) is the v1
// implementation; Telegram and the bot come later behind the same interface.
package notify

import (
	"context"

	"github.com/duck1201/monitor-de-usados/internal/alert"
)

// Notifier delivers alerts. It returns how many alerts, in order, were
// delivered before any error, so only those get recorded and the rest stay
// pending for the next round.
type Notifier interface {
	Send(ctx context.Context, alerts []alert.Alert) (delivered int, err error)
}
