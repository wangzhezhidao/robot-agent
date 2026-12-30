package ddd

import (
	"context"
	"encoding/json"

	"gofr.dev/pkg/gofr"
)

// PreCommandHandles CQRS 契合Command的,统一进行路由（无返回值版本）
func PreCommandHandles(command string) gofr.Handler {
	return func(ctx *gofr.Context) (any, error) {
		var rawMsg json.RawMessage
		if err := ctx.Bind(&rawMsg); err != nil {
			return nil, err
		}
		bgCtx := context.Background()
		return nil, HandCommand(bgCtx, rawMsg, command)
	}
}

// PreCommandDeals CQRS 契合Command的,统一进行路由（带返回值版本）
func PreCommandDeals(command string) gofr.Handler {
	return func(ctx *gofr.Context) (any, error) {
		var rawMsg json.RawMessage
		if err := ctx.Bind(&rawMsg); err != nil {
			return nil, err
		}
		bgCtx := context.Background()
		return DealCommand(bgCtx, rawMsg, command)
	}
}
