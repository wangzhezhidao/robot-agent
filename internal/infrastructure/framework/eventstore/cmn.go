// Package eventstore 提供可注入的 EventStore，用于事件溯源（Event Sourcing）。
// 默认使用内存存储（适合开发/测试）。生产环境请替换为持久化实现。
package eventstore

import (
	eh "github.com/looplab/eventhorizon"
	"github.com/looplab/eventhorizon/eventstore/memory"
)

var store eh.EventStore

// Init 注入 EventStore，在 main.go 的 OnStart 中调用。
// 生产环境可传入 MySQL/MongoDB 实现替代内存存储。
func Init(s eh.EventStore) {
	store = s
}

// Get 返回当前 EventStore；若未注入则自动创建内存存储（fallback）。
func Get() eh.EventStore {
	if store == nil {
		s, _ := memory.NewEventStore()
		store = s
	}
	return store
}
