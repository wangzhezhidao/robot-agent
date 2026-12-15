package bus

import (
	"context"
	"errors"
	"fmt"
	"sync"

	eh "github.com/looplab/eventhorizon"
)

// ErrHandlerNotFound 在没有注册对应 CommandDealer 时由 DealerCommand 返回。
var ErrHandlerNotFound = errors.New("no handlers for command")

var dealers = map[eh.CommandType]CommandDealer{}
var dealersMu sync.RWMutex

// CommandDealer 是支持同步返回值的命令处理接口，与 eh.CommandHandler 并行存在。
type CommandDealer interface {
	DealCommand(context.Context, eh.Command) (any, error)
}

// DealerCommand 按命令类型路由到对应的 CommandDealer 并返回结果。
func DealerCommand(ctx context.Context, cmd eh.Command) (any, error) {
	dealersMu.RLock()
	defer dealersMu.RUnlock()

	if dealer, ok := dealers[cmd.CommandType()]; ok {
		return dealer.DealCommand(ctx, cmd)
	}

	return nil, ErrHandlerNotFound
}

// SetDealer 注册 CommandDealer，重复注册同一 CommandType 时 panic。
// 设计为在 init() 中调用，与 RegisterESHandler / RegisterHandler 保持一致的快速失败策略。
func SetDealer(dealer CommandDealer, cmdTypes ...eh.CommandType) {
	dealersMu.Lock()
	defer dealersMu.Unlock()

	for _, ct := range cmdTypes {
		if _, ok := dealers[ct]; ok {
			panic(fmt.Sprintf("bus.SetDealer: handler already set for command type %q", ct))
		}
		dealers[ct] = dealer
	}
}
