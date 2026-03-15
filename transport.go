package justanalytics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// batchTransport collects spans, errors, logs, and metrics in channel-based
// queues and sends them in batches to the JustAnalytics server.
//
// It uses a goroutine-based sender with periodic and size-based flushing.
// Graceful shutdown is handled via sync.WaitGroup.
type batchTransport struct {
	serverURL    string
	apiKey       string
	siteID       string
	debug        bool
	maxBatchSize int
	httpClient   *http.Client

	spanCh   chan spanPayload
	errorCh  chan errorPayload
	logCh    chan logPayload
	metricCh chan metricPayload

	flushCh chan struct{} // signal an immediate flush
	stopCh  chan struct{} // signal shutdown
	wg       sync.WaitGroup
}

// transportConfig holds configuration for the batch transport.
type transportConfig struct {
	serverURL     string
	apiKey        string
	siteID        string
	debug         bool
	flushInterval time.Duration
	maxBatchSize  int
}

// newBatchTransport creates and starts a new batch transport.
func newBatchTransport(cfg transportConfig) *batchTransport {
	bufSize := cfg.maxBatchSize * 10
	if bufSize < 1000 {
		bufSize = 1000
	}

	t := &batchTransport{
		serverURL:    cfg.serverURL,
		apiKey:       cfg.apiKey,
		siteID:       cfg.siteID,
		debug:        cfg.debug,
		maxBatchSize: cfg.maxBatchSize,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		spanCh:   make(chan spanPayload, bufSize),
		errorCh:  make(chan errorPayload, bufSize),
		logCh:    make(chan logPayload, bufSize),
		metricCh: make(chan metricPayload, bufSize),
		flushCh:  make(chan struct{}, 1),
		stopCh:   make(chan struct{}),
	}

	t.wg.Add(1)
	go t.run(cfg.flushInterval)

	return t
}

// enqueueSpan adds a span to the send queue.
func (t *batchTransport) enqueueSpan(p spanPayload) {
	select {
	case t.spanCh <- p:
	default:
		if t.debug {
			log.Println("[JustAnalytics] Span buffer full, dropping span")
		}
	}
	// Trigger immediate flush if buffer has enough items
	if len(t.spanCh) >= t.maxBatchSize {
		t.triggerFlush()
	}
}

// enqueueError adds an error to the send queue.
func (t *batchTransport) enqueueError(p errorPayload) {
	select {
	case t.errorCh <- p:
	default:
		if t.debug {
			log.Println("[JustAnalytics] Error buffer full, dropping error")
		}
	}
	if len(t.errorCh) >= t.maxBatchSize {
		t.triggerFlush()
	}
}

// enqueueLog adds a log entry to the send queue.
func (t *batchTransport) enqueueLog(p logPayload) {
	select {
	case t.logCh <- p:
	default:
		if t.debug {
			log.Println("[JustAnalytics] Log buffer full, dropping log")
		}
	}
	if len(t.logCh) >= t.maxBatchSize {
		t.triggerFlush()
	}
}

// enqueueMetric adds a metric to the send queue.
func (t *batchTransport) enqueueMetric(p metricPayload) {
	select {
	case t.metricCh <- p:
	default:
		if t.debug {
			log.Println("[JustAnalytics] Metric buffer full, dropping metric")
		}
	}
	if len(t.metricCh) >= t.maxBatchSize {
		t.triggerFlush()
	}
}

// triggerFlush signals the sender goroutine to flush immediately.
func (t *batchTransport) triggerFlush() {
	select {
	case t.flushCh <- struct{}{}:
	default:
		// flush already pending
	}
}

// flush drains all channels and sends their contents.
func (t *batchTransport) flush() {
	t.flushSpans()
	t.flushErrors()
	t.flushLogs()
	t.flushMetrics()
}

// stop signals the sender goroutine to stop and waits for it to finish.
// It flushes any remaining items before returning.
func (t *batchTransport) stop() {
	close(t.stopCh)
	t.wg.Wait()
}

// run is the main loop for the sender goroutine.
func (t *batchTransport) run(flushInterval time.Duration) {
	defer t.wg.Done()

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			t.flush()
		case <-t.flushCh:
			t.flush()
		case <-t.stopCh:
			t.flush()
			return
		}
	}
}

// flushSpans drains the span channel and sends spans in batches.
func (t *batchTransport) flushSpans() {
	batch := t.drainSpans()
	if len(batch) == 0 {
		return
	}

	// Send in chunks of maxBatchSize
	for i := 0; i < len(batch); i += t.maxBatchSize {
		end := i + t.maxBatchSize
		if end > len(batch) {
			end = len(batch)
		}
		chunk := batch[i:end]
		body := struct {
			Spans []spanPayload `json:"spans"`
		}{Spans: chunk}

		t.sendJSON("/api/ingest/spans", body, fmt.Sprintf("%d span(s)", len(chunk)))
	}
}

// flushErrors drains the error channel and sends errors individually.
func (t *batchTransport) flushErrors() {
	for {
		select {
		case p := <-t.errorCh:
			t.sendJSON("/api/ingest/errors", p, "error event")
		default:
			return
		}
	}
}

// flushLogs drains the log channel and sends logs in batches.
func (t *batchTransport) flushLogs() {
	batch := t.drainLogs()
	if len(batch) == 0 {
		return
	}

	for i := 0; i < len(batch); i += t.maxBatchSize {
		end := i + t.maxBatchSize
		if end > len(batch) {
			end = len(batch)
		}
		chunk := batch[i:end]
		body := struct {
			Logs []logPayload `json:"logs"`
		}{Logs: chunk}

		t.sendJSON("/api/ingest/logs", body, fmt.Sprintf("%d log(s)", len(chunk)))
	}
}

// flushMetrics drains the metric channel and sends metrics in batches.
func (t *batchTransport) flushMetrics() {
	batch := t.drainMetrics()
	if len(batch) == 0 {
		return
	}

	for i := 0; i < len(batch); i += t.maxBatchSize {
		end := i + t.maxBatchSize
		if end > len(batch) {
			end = len(batch)
		}
		chunk := batch[i:end]
		body := struct {
			Metrics []metricPayload `json:"metrics"`
		}{Metrics: chunk}

		t.sendJSON("/api/ingest/metrics", body, fmt.Sprintf("%d metric(s)", len(chunk)))
	}
}

// drainSpans reads all available spans from the channel.
func (t *batchTransport) drainSpans() []spanPayload {
	var batch []spanPayload
	for {
		select {
		case p := <-t.spanCh:
			batch = append(batch, p)
		default:
			return batch
		}
	}
}

// drainLogs reads all available log entries from the channel.
func (t *batchTransport) drainLogs() []logPayload {
	var batch []logPayload
	for {
		select {
		case p := <-t.logCh:
			batch = append(batch, p)
		default:
			return batch
		}
	}
}

// drainMetrics reads all available metrics from the channel.
func (t *batchTransport) drainMetrics() []metricPayload {
	var batch []metricPayload
	for {
		select {
		case p := <-t.metricCh:
			batch = append(batch, p)
		default:
			return batch
		}
	}
}

// sendJSON marshals the payload and sends it to the given path.
func (t *batchTransport) sendJSON(path string, payload interface{}, description string) {
	data, err := json.Marshal(payload)
	if err != nil {
		if t.debug {
			log.Printf("[JustAnalytics] Failed to marshal %s: %v\n", description, err)
		}
		return
	}

	url := t.serverURL + path
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		if t.debug {
			log.Printf("[JustAnalytics] Failed to create request for %s: %v\n", description, err)
		}
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.apiKey)
	req.Header.Set("X-Site-ID", t.siteID)
	req.Header.Set("User-Agent", "justanalytics-go/"+Version)

	resp, err := t.httpClient.Do(req)
	if err != nil {
		if t.debug {
			log.Printf("[JustAnalytics] Network error sending %s: %v\n", description, err)
		}
		return
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if t.debug {
			log.Printf("[JustAnalytics] Sent %s successfully\n", description)
		}
	} else if resp.StatusCode == 429 {
		if t.debug {
			log.Printf("[JustAnalytics] Rate limited (429) sending %s\n", description)
		}
	} else {
		if t.debug {
			body, _ := io.ReadAll(resp.Body)
			log.Printf("[JustAnalytics] HTTP %d sending %s: %s\n", resp.StatusCode, description, string(body))
		}
	}
}
