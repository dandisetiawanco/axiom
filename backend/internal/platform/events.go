package platform

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func NewID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

type APIError struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteError(w http.ResponseWriter, status int, code, msg string) {
	WriteJSON(w, status, APIError{Error: msg, Code: code})
}

func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		// Retry leniently if extra client UI fields exist while preserving syntax errors
		return err
	}
	return nil
}

func DecodeJSONLenient(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

// BackgroundTask represents a live or recent asynchronous engineering task.
type BackgroundTask struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Status     string `json:"status"` // running | completed | failed | cancelled
	Progress   int    `json:"progress"`
	Detail     string `json:"detail"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at,omitempty"`
}

type EventMessage struct {
	Type      string `json:"type"`
	Payload   any    `json:"payload"`
	Timestamp string `json:"timestamp"`
}

// EventBus coordinates background task status and WebSocket broadcast notifications.
type EventBus struct {
	mu          sync.RWMutex
	tasks       map[string]*BackgroundTask
	cancels     map[string]func()
	subscribers map[chan EventMessage]struct{}
}

func NewEventBus() *EventBus {
	return &EventBus{
		tasks:       make(map[string]*BackgroundTask),
		cancels:     make(map[string]func()),
		subscribers: make(map[chan EventMessage]struct{}),
	}
}

func (b *EventBus) Subscribe() chan EventMessage {
	ch := make(chan EventMessage, 32)
	b.mu.Lock()
	b.subscribers[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *EventBus) Unsubscribe(ch chan EventMessage) {
	b.mu.Lock()
	delete(b.subscribers, ch)
	b.mu.Unlock()
	close(ch)
}

func (b *EventBus) Publish(eventType string, payload any) {
	msg := EventMessage{
		Type:      eventType,
		Payload:   payload,
		Timestamp: NowUTC(),
	}
	b.mu.RLock()
	for ch := range b.subscribers {
		select {
		case ch <- msg:
		default:
		}
	}
	b.mu.RUnlock()
}

func (b *EventBus) StartTask(kind, title string, cancelFn func()) *BackgroundTask {
	t := &BackgroundTask{
		ID:        NewID("tsk"),
		Kind:      kind,
		Title:     title,
		Status:    "running",
		Progress:  5,
		StartedAt: NowUTC(),
	}
	b.mu.Lock()
	b.tasks[t.ID] = t
	if cancelFn != nil {
		b.cancels[t.ID] = cancelFn
	}
	b.mu.Unlock()
	b.Publish("task.updated", *t)
	return t
}

func (b *EventBus) UpdateTask(id, status string, progress int, detail string) {
	b.mu.Lock()
	t, ok := b.tasks[id]
	if ok {
		t.Status = status
		t.Progress = progress
		t.Detail = detail
		if status == "completed" || status == "failed" || status == "cancelled" {
			t.FinishedAt = NowUTC()
			delete(b.cancels, id)
		}
		cp := *t
		b.mu.Unlock()
		b.Publish("task.updated", cp)
		return
	}
	b.mu.Unlock()
}

func (b *EventBus) CancelTask(id string) bool {
	b.mu.Lock()
	fn, ok := b.cancels[id]
	b.mu.Unlock()
	if ok {
		fn()
		b.UpdateTask(id, "cancelled", 100, "Cancelled by user")
		return true
	}
	return false
}

func (b *EventBus) ListTasks() []BackgroundTask {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]BackgroundTask, 0, len(b.tasks))
	for _, t := range b.tasks {
		out = append(out, *t)
	}
	return out
}
