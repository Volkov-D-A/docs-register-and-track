package logging

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const seqRequestTimeout = 5 * time.Second

// SeqAsyncWriter реализует асинхронную отправку логов в Seq через io.Writer.
type SeqAsyncWriter struct {
	url    string
	client *http.Client
	ch     chan []byte
	done   chan struct{}
	once   sync.Once
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.RWMutex
	closed bool
}

// NewSeqAsyncWriter создает новый Writer для Seq.
func NewSeqAsyncWriter(url string) *SeqAsyncWriter {
	ctx, cancel := context.WithCancel(context.Background())
	w := &SeqAsyncWriter{
		ctx:    ctx,
		cancel: cancel,
		url:    fmt.Sprintf("%s/api/events/raw", url),
		client: &http.Client{Timeout: seqRequestTimeout},
		ch:     make(chan []byte, 1000), // Буфер на 1000 сообщений, чтобы не блокировать потоки
		done:   make(chan struct{}),
	}
	go w.start()
	return w
}

// Write ставит сообщение в очередь. При переполнении сервер продолжает обработку запроса.
func (w *SeqAsyncWriter) Write(p []byte) (n int, err error) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if w.closed {
		return len(p), nil
	}

	// Копируем срез, так как p может быть переиспользован slog-ом
	msg := make([]byte, len(p))
	copy(msg, p)

	select {
	case w.ch <- msg:
		return len(p), nil
	default:
		return len(p), nil
	}
}

// start обрабатывает фоновую отправку логов.
func (w *SeqAsyncWriter) start() {
	defer close(w.done)
	for msg := range w.ch {
		if w.ctx.Err() == nil {
			w.send(msg)
		}
	}
}

// send выполняет HTTP POST запрос к Seq.
func (w *SeqAsyncWriter) send(msg []byte) {
	req, err := http.NewRequestWithContext(w.ctx, http.MethodPost, w.url, bytes.NewReader(msg))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/vnd.serilog.clef")

	resp, err := w.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
}

// Close даёт очереди суммарно один таймаут HTTP-запроса, включая активную отправку.
func (w *SeqAsyncWriter) Close() error {
	w.once.Do(func() {
		w.mu.Lock()
		w.closed = true
		close(w.ch)
		w.mu.Unlock()
		timer := time.AfterFunc(seqRequestTimeout, w.cancel)
		<-w.done
		timer.Stop()
		w.cancel()
	})
	return nil
}
