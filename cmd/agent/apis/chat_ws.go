package apis

import (
	"context"
	"fmt"
	"net"

	"github.com/wangzhezhidao/robot-agent/internal/application"
	"github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/logs"
	"gofr.dev/pkg/gofr"
)

// chatInbound 从客户端收到的一条指令。
type chatInbound struct {
	action string
}

// chatSocket 处理 /api/v1/chat 的一条 WebSocket 长连接会话。
//
// GoFr 会在外层循环里反复调用 handler，并把返回值当作一帧文本写回连接，
// 所以阻塞式读和流式推送没法同时做。这里把整个会话收敛在一次 handler 调用内：
// 一个协程专门读客户端指令，主循环同时消费"领域日志事件"和"客户端指令"，
// 统一由主循环写 socket（避免并发写），会话结束时返回包装 net.ErrClosed 的错误，
// 让 GoFr 跳出循环并关闭连接。
func chatSocket(ctx *gofr.Context) (any, error) {
	// 订阅生命周期严格绑定到本次会话，连接退出即退订
	subCtx, cancelSub := context.WithCancel(ctx)
	defer cancelSub()

	// 下行事件由应用层封装好，传输层只负责发送
	events, unsubscribe := application.SubscribeFileCopyLogs(subCtx)
	defer unsubscribe()

	if err := writeSocket(ctx, map[string]any{"event": "connected"}); err != nil {
		return nil, err
	}

	inbound := make(chan chatInbound, 8)
	readErr := make(chan error, 1)
	go readClientMessages(ctx, inbound, readErr, subCtx.Done())

	for {
		select {
		case <-ctx.Done():
			return nil, closedSocket("chat session cancelled")
		case err := <-readErr:
			// 客户端断开或读失败，结束会话
			logs.Infof("Chat WS 连接结束: %v", err)
			return nil, closedSocket("chat connection closed")
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if err := writeSocket(ctx, ev); err != nil {
				return nil, err
			}
		case msg, ok := <-inbound:
			if !ok {
				inbound = nil
				continue
			}
			if err := handleChatAction(ctx, msg); err != nil {
				return nil, err
			}
		}
	}
}

// readClientMessages 串行读取客户端消息。WebSocket 的读不允许并发，
// 因此整条连接只有这一个读取方，读到错误就通知主循环结束会话。
func readClientMessages(ctx *gofr.Context, inbound chan<- chatInbound, readErr chan<- error, done <-chan struct{}) {
	defer close(inbound)

	for {
		var payload map[string]any
		if err := ctx.Bind(&payload); err != nil {
			select {
			case readErr <- err:
			case <-done:
			}
			return
		}

		action, _ := payload["action"].(string)
		select {
		case inbound <- chatInbound{action: action}:
		case <-done:
			return
		}
	}
}

// handleChatAction 处理客户端指令，目前支持 ping 心跳。
func handleChatAction(ctx *gofr.Context, msg chatInbound) error {
	switch msg.action {
	case "ping":
		return writeSocket(ctx, map[string]any{"event": "pong"})
	default:
		return writeSocket(ctx, map[string]any{
			"event": "error",
			"data":  "unknown action: " + msg.action,
		})
	}
}

// writeSocket 发送一帧下行消息。写失败一律视为连接失效：GoFr 对外层循环里
// "非致命错误"记录后会继续调用 handler，那样会产生第二个会话副本，所以这里
// 统一转成可退出循环的错误。
func writeSocket(ctx *gofr.Context, data any) error {
	if err := ctx.WriteMessageToSocket(data); err != nil {
		logs.Errorf("Chat WS 写入失败: %v", err)
		return closedSocket("chat write failed")
	}
	return nil
}

// closedSocket 返回带 net.ErrClosed 的错误，GoFr 据此判定连接已失效并跳出处理循环。
func closedSocket(reason string) error {
	return fmt.Errorf("%s: %w", reason, net.ErrClosed)
}
