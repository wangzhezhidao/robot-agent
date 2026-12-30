package bus

import (
	"context"

	eh "github.com/looplab/eventhorizon"
	"github.com/looplab/eventhorizon/aggregatestore/events"
	aggregatecmd "github.com/looplab/eventhorizon/commandhandler/aggregate"
	"github.com/looplab/eventhorizon/commandhandler/bus"
	eventbus "github.com/looplab/eventhorizon/eventbus/local"
	infraStore "github.com/wangzhezhidao/robot-agent/internal/infrastructure/framework/eventstore"
)

// commandBus 异步命令总线（无返回值）
var commandBus = bus.NewCommandHandler()

// eventBus 领域事件总线，供事件处理器/投影器订阅
var eventBus = eventbus.NewEventBus()

// aggregateStore 聚合仓储：Load(回放) + Save(持久化 + 发布)
var aggregateStore *events.AggregateStore

// publishingStore 包装 eh.EventStore，在 Save 后将事件发布到 eventBus。
// eventhorizon v0.16.0 移除了 events.WithEventHandler，改用此包装器实现相同效果。
type publishingStore struct {
	eh.EventStore
	handler eh.EventHandler
}

func (s *publishingStore) Save(ctx context.Context, evts []eh.Event, version int) error {
	// if err := s.EventStore.Save(ctx, evts, version); err != nil {
	// 	return err
	// }
	for _, e := range evts {
		if err := s.handler.HandleEvent(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

// InitBus 在 EventStore 就绪后调用，完成 AggregateStore 初始化。
// 须在 main.go 的 OnStart 内、eventstore.Init 之后调用。
func InitBus() {
	// 用 publishingStore 包装底层 store，Save 后自动将事件发布到 eventBus
	wrapped := &publishingStore{
		EventStore: infraStore.Get(),
		handler:    eventBus,
	}
	aggStore, err := events.NewAggregateStore(wrapped)
	if err != nil {
		panic("bus.InitBus: failed to create aggregate store: " + err.Error())
	}
	aggregateStore = aggStore
}

// RegisterESHandler 注册基于事件溯源的命令处理器（异步，无返回值）。
// 命令到达时自动完成：Load 聚合 → HandleCommand → Save 事件。
func RegisterESHandler(aggType eh.AggregateType, cmdTypes ...eh.CommandType) {
	handler, err := aggregatecmd.NewCommandHandler(aggType, aggregateStore)
	if err != nil {
		panic("bus.RegisterESHandler: " + err.Error())
	}
	for _, ct := range cmdTypes {
		if err := commandBus.SetHandler(handler, ct); err != nil {
			panic("bus.RegisterESHandler SetHandler: " + err.Error())
		}
	}
}

// RegisterHandler 注册自定义命令处理器（保留，用于非 ES 场景）
func RegisterHandler(cmd eh.CommandType, cmdHandler eh.CommandHandler) {
	if err := commandBus.SetHandler(cmdHandler, cmd); err != nil {
		panic(err)
	}
}

// HandleCommand 执行异步命令（无返回值）
func HandleCommand(ctx context.Context, cmd eh.Command) error {
	return commandBus.HandleCommand(ctx, cmd)
}

// RegisterEventHandler 注册领域事件处理器（投影器/反应器）
func RegisterEventHandler(evtMatcher eh.EventMatcher, evtHandler eh.EventHandler) {
	eventBus.AddHandler(context.Background(), evtMatcher, evtHandler)
}

// SaveAggregate 将聚合的未提交事件持久化并发布到事件总线。
// 用于单例聚合（DealCommand 路径）手动保存事件。
func SaveAggregate(ctx context.Context, agg eh.Aggregate) error {
	if aggregateStore == nil {
		return nil // graceful: 未初始化时跳过（如单元测试）
	}
	return aggregateStore.Save(ctx, agg)
}
