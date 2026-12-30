package collector

import (
	"sync"
)

// UploadQueue 基于读写锁 + map 实现的上传队列
type UploadQueue struct {
	mu    sync.RWMutex
	items map[string]*UploadItem
}

func NewUploadQueue() *UploadQueue {
	return &UploadQueue{
		items: make(map[string]*UploadItem),
	}
}

// Set 入队列。
func (q *UploadQueue) Set(key string, item *UploadItem) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items[key] = item
}

// Get 根据 key 返回对应的 UploadItem，不存在时返回 false。
func (q *UploadQueue) Get(key string) (*UploadItem, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	item, exists := q.items[key]
	return item, exists
}

// Update 根据 key 修改对应的 UploadItem，key 不存在时返回错误。
func (q *UploadQueue) Update(key string, item *UploadItem) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, exists := q.items[key]; !exists {
		q.Set(key, item)
	}
	q.items[key] = item
	return nil
}

// Remove 根据 key 删除队列中的元素。
func (q *UploadQueue) Remove(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()

	delete(q.items, key)
}

// Range 遍历队列中所有元素，fn 返回 false 时停止遍历。
// fn 内部不可再调用 UploadQueue 的加锁方法，否则会死锁。
func (q *UploadQueue) Range(fn func(key string, item *UploadItem) bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()

	for k, v := range q.items {
		if !fn(k, v) {
			break
		}
	}
}

// Len 返回队列当前元素数量。
func (q *UploadQueue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	return len(q.items)
}
