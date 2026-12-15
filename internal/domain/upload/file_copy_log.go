package upload

import (
	"context"
	"sync"
)

// fileCopyLogSubBuffer 单个订阅者的缓冲深度。慢消费者溢出时丢弃最新日志，
// 避免订阅端反过来阻塞文件复制流程。
const fileCopyLogSubBuffer = 200

// fileCopyLogHub 把 cpFileLogs 中的文件复制进度日志扇出给多个订阅者（WS 长连接）。
//
// cpFileLogs 是单消费者 channel：hub 的 pump 协程是它唯一的读取方，持续排空后
// 再广播给当前订阅者。这样即使没有任何 WS 客户端，定时复制任务也不会因为
// channel 写满而卡住。
type fileCopyLogHub struct {
	mu      sync.Mutex
	subs    map[chan string]struct{}
	started sync.Once
}

func newFileCopyLogHub() *fileCopyLogHub {
	return &fileCopyLogHub{subs: make(map[chan string]struct{})}
}

// start 保证 src 只被一个 pump 协程消费，重复调用无副作用。
func (h *fileCopyLogHub) start(ctx context.Context, src <-chan string) {
	h.started.Do(func() {
		go h.pump(ctx, src)
	})
}

func (h *fileCopyLogHub) pump(ctx context.Context, src <-chan string) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-src:
			if !ok {
				return
			}
			h.broadcast(msg)
		}
	}
}

func (h *fileCopyLogHub) broadcast(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
			// 订阅者来不及消费，丢弃这条，保证复制任务不被阻塞
		}
	}
}

// subscribe 注册一个订阅者，返回只读日志流和退订函数。
// ctx 取消时自动退订，退订函数可重复调用。
func (h *fileCopyLogHub) subscribe(ctx context.Context) (<-chan string, func()) {
	ch := make(chan string, fileCopyLogSubBuffer)

	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			// 在锁内删除并关闭，杜绝 pump 向已关闭 channel 发送
			delete(h.subs, ch)
			close(ch)
			h.mu.Unlock()
		})
	}

	go func() {
		<-ctx.Done()
		unsubscribe()
	}()

	return ch, unsubscribe
}

// SubscribeFileCopyLogs 订阅文件复制进度日志流。
// 返回的 cancel 必须调用（或取消 ctx），用于退订并释放订阅缓冲。
func (a *uploadAggregate) SubscribeFileCopyLogs(ctx context.Context) (logCh <-chan string, cancel func()) {
	// pump 的生命周期跟随进程，不能绑定在某个订阅者的 ctx 上
	a.fileCopyLogs.start(context.Background(), a.cpFileLogs)

	return a.fileCopyLogs.subscribe(ctx)
}

// StartFileCopyLogPump 提前启动日志排空协程，保证没有 WS 订阅者时
// 文件复制定时任务也不会被写满的 cpFileLogs 阻塞。
func (a *uploadAggregate) StartFileCopyLogPump() {
	a.fileCopyLogs.start(context.Background(), a.cpFileLogs)
}
