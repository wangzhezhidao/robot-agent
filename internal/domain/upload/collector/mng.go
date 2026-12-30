package collector

import (
	"strings"
	"sync"
)

// Manager 负责 CollectorSvc 的生命周期管理。
// 以 ak 为 key，缓存对应的 CollectorSvc 实例。
type Manager struct {
	collectors sync.Map // map[string]*CollectorSvc
}

var defaultManager = &Manager{}

// GetOrCreate 根据 ak 获取 CollectorSvc；不存在时创建并缓存后返回。
func (m *Manager) GetOrCreate(ak string) *CollectorSvc {
	ak = strings.TrimSpace(ak)

	if val, ok := m.collectors.Load(ak); ok {
		return val.(*CollectorSvc)
	}

	created := NewCollectorSvc(ak)
	actual, _ := m.collectors.LoadOrStore(ak, created)

	return actual.(*CollectorSvc)
}

// Remove 删除指定 ak 对应的实例缓存。
func (m *Manager) Remove(ak string) {
	ak = strings.TrimSpace(ak)

	if val, ok := m.collectors.Load(ak); ok {
		svc := val.(*CollectorSvc)
		svc.Close()
	}

	m.collectors.Delete(ak)
}

// Count 返回当前缓存中的实例数量。
func (m *Manager) Count() int {
	count := 0
	m.collectors.Range(func(_, _ any) bool {
		count++
		return true
	})

	return count
}

// Range 遍历当前缓存中的所有 CollectorSvc。
// fn 返回 false 时会提前停止遍历。
func Range(fn func(ak string, svc *CollectorSvc) bool) {
	if fn == nil || defaultManager == nil {
		return
	}

	defaultManager.collectors.Range(func(k, v any) bool {
		ak, ok := k.(string)
		if !ok {
			return true
		}

		svc, ok := v.(*CollectorSvc)
		if !ok || svc == nil {
			return true
		}

		return fn(ak, svc)
	})
}

// GetCollectorSvc 使用默认管理器按 ak 获取或创建实例。
func GetCollectorSvc(ak string) *CollectorSvc {
	return defaultManager.GetOrCreate(ak)
}

// RemoveCollectorSvc 使用默认管理器删除实例缓存。
func RemoveCollectorSvc(ak string) {
	defaultManager.Remove(ak)
}
