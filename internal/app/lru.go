package app

import (
	"container/list"
	"context"
	"fmt"
	"sync"
)

type lruEntry[V any] struct {
	key   string
	value V
	size  int
}

// lruCache 是按条目数与可选总字节数双重上限淘汰的线程安全缓存。
// 存入的切片值在缓存期间视为只读。
type lruCache[V any] struct {
	mu       sync.Mutex
	maxItems int
	maxBytes int
	sizeFn   func(V) int
	bytes    int
	ll       *list.List
	items    map[string]*list.Element
}

func newLRUCache[V any](maxItems, maxBytes int, sizeFn func(V) int) *lruCache[V] {
	if maxItems <= 0 {
		maxItems = 64
	}
	return &lruCache[V]{
		maxItems: maxItems,
		maxBytes: maxBytes,
		sizeFn:   sizeFn,
		ll:       list.New(),
		items:    make(map[string]*list.Element),
	}
}

func (c *lruCache[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero V
	el, ok := c.items[key]
	if !ok {
		return zero, false
	}
	c.ll.MoveToFront(el)
	return el.Value.(*lruEntry[V]).value, true
}

func (c *lruCache[V]) Put(key string, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	size := 0
	if c.sizeFn != nil {
		size = c.sizeFn(value)
	}
	if c.maxBytes > 0 && size > c.maxBytes {
		return
	}
	if el, ok := c.items[key]; ok {
		entry := el.Value.(*lruEntry[V])
		c.bytes -= entry.size
		entry.value = value
		entry.size = size
		c.bytes += size
		c.ll.MoveToFront(el)
	} else {
		entry := &lruEntry[V]{key: key, value: value, size: size}
		el := c.ll.PushFront(entry)
		c.items[key] = el
		c.bytes += size
	}
	c.evictLocked()
}

func (c *lruCache[V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ll.Init()
	clear(c.items)
	c.bytes = 0
}

func (c *lruCache[V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

func (c *lruCache[V]) evictLocked() {
	for c.ll.Len() > c.maxItems || (c.maxBytes > 0 && c.bytes > c.maxBytes && c.ll.Len() > 0) {
		back := c.ll.Back()
		if back == nil {
			break
		}
		entry := back.Value.(*lruEntry[V])
		c.ll.Remove(back)
		delete(c.items, entry.key)
		c.bytes -= entry.size
	}
}

type inflightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// inflightGroup 合并同一 key 的并发请求，等待方可通过 ctx 取消自己的等待。
type inflightGroup[T any] struct {
	mu    sync.Mutex
	calls map[string]*inflightCall[T]
}

// Do 在合并键未命中时执行 fn，同一时刻相同 key 只执行一次 fn。
func (g *inflightGroup[T]) Do(ctx context.Context, key string, fn func() (T, error)) (val T, err error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*inflightCall[T])
	}
	if call, ok := g.calls[key]; ok {
		g.mu.Unlock()
		select {
		case <-call.done:
			return call.val, call.err
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
	call := &inflightCall[T]{done: make(chan struct{})}
	g.calls[key] = call
	g.mu.Unlock()

	defer func() {
		if r := recover(); r != nil {
			var zero T
			val, err = zero, fmt.Errorf("并发请求处理异常: %v", r)
		}
		call.val, call.err = val, err
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(call.done)
	}()
	val, err = fn()
	return val, err
}
