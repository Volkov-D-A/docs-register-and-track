package logging

import (
	"fmt"
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

type seqRequest struct {
	method, path, contentType, body string
	err                             error
}

type seqTestTransport struct {
	received chan seqRequest
	release  <-chan struct{}
}

func (rt *seqTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	rt.received <- seqRequest{r.Method, r.URL.Path, r.Header.Get("Content-Type"), string(body), err}
	select {
	case <-rt.release:
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: http.StatusAccepted, Body: http.NoBody}, nil
}

func TestSeqAsyncWriterCloseFlushesBufferedLogs(t *testing.T) {
	const count = 10
	received := make(chan seqRequest, count+1)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	writer := NewSeqAsyncWriter("http://seq.test")
	writer.client = &http.Client{Transport: &seqTestTransport{received, release}}

	payload := func(i int) string { return fmt.Sprintf(`{"@m":"test %d"}`, i) }
	write := func(i int) {
		t.Helper()
		n, err := writer.Write([]byte(payload(i)))
		require.NoError(t, err)
		require.Equal(t, len(payload(i)), n)
	}
	checkRequest := func(i int) {
		t.Helper()
		select {
		case req := <-received:
			require.NoError(t, req.err)
			require.Equal(t, seqRequest{method: http.MethodPost, path: "/api/events/raw", contentType: "application/vnd.serilog.clef", body: payload(i)}, req)
		case <-time.After(3 * time.Second):
			t.Fatalf("log %d was not sent", i)
		}
	}
	write(0)
	checkRequest(0)
	for i := 1; i < count; i++ {
		write(i)
	}
	done := make(chan error, 1)
	go func() { done <- writer.Close() }()
	require.Eventually(t, func() bool {
		writer.mu.RLock()
		defer writer.mu.RUnlock()
		return writer.closed
	}, 3*time.Second, time.Millisecond)
	close(release)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not finish draining")
	}
	require.Len(t, received, count-1)
	for i := 1; i < count; i++ {
		checkRequest(i)
	}
	require.NoError(t, writer.Close())
	write(count)
	require.Empty(t, received)
	require.Empty(t, writer.ch)
}

func TestSeqAsyncWriterShutdownCancelsStalledDelivery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writer := NewSeqAsyncWriter("http://seq.test")
		received := make(chan seqRequest, 3)
		writer.client.Transport = &seqTestTransport{received: received}
		for range 3 {
			_, err := writer.Write([]byte("event"))
			require.NoError(t, err)
		}
		<-received
		started := time.Now()
		require.NoError(t, writer.Close())
		require.LessOrEqual(t, time.Since(started), seqRequestTimeout)
		require.Empty(t, writer.ch)
	})
}
