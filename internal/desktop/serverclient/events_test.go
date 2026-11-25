package serverclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReadEventsHandlesFramesAndStopsAtTerminal(t *testing.T) {
	var names []string
	err := readEvents(strings.NewReader(": keepalive\r\nevent: resync\r\ndata: null\r\n\r\nevent: operation\ndata: {\ndata: }\n\n"), func(name string, data []byte) bool {
		names = append(names, name)
		if name == "operation" {
			require.Equal(t, "{\n}", string(data))
			return false
		}
		return true
	})
	require.ErrorIs(t, err, errStopEvents)
	require.Equal(t, []string{"resync", "operation"}, names)
}

func TestSessionStreamReconnectsAndStopsWithSession(t *testing.T) {
	var connections atomic.Int32
	const requestTimeout = 100 * time.Millisecond
	secondClosed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"accessToken":"private-token","user":{"id":"user-id"}}`)
			return
		}
		if r.URL.Path == "/api/v1/auth/logout" {
			w.WriteHeader(204)
			return
		}
		if r.Header.Get("Authorization") != "Bearer private-token" {
			w.WriteHeader(401)
			return
		}
		connection := connections.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: resync\ndata: null\n\n")
		w.(http.Flusher).Flush()
		if connection == 2 {
			defer close(secondClosed)
			timer := time.NewTimer(3 * requestTimeout)
			defer timer.Stop()
			select {
			case <-r.Context().Done():
				return
			case <-timer.C:
			}
			io.WriteString(w, "event: user-events\ndata: null\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}
	}))
	defer srv.Close()
	c, err := NewWithOptions(srv.URL, Options{AllowInsecureHTTP: true})
	require.NoError(t, err)
	// Prove that the ordinary short request timeout does not terminate the stream.
	c.http.Timeout = requestTimeout
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	events := make(chan LiveEvent, 8)
	c.ConfigureEvents(ctx, func(e LiveEvent) { events <- e })
	_, err = c.Login(ctx, "user", "password")
	require.NoError(t, err)
	for range 2 {
		select {
		case e := <-events:
			require.Equal(t, "resync", e.Topic)
			require.Equal(t, c.SessionState().Revision, e.Revision)
		case <-time.After(5 * time.Second):
			t.Fatal("missing reconnect snapshot")
		}
	}
	select {
	case e := <-events:
		require.Equal(t, "user-events", e.Topic)
		require.Equal(t, c.SessionState().Revision, e.Revision)
	case <-secondClosed:
		t.Fatal("reconnected SSE request closed before delayed event")
	case <-time.After(3 * time.Second):
		t.Fatal("missing delayed event on reconnected stream")
	}
	require.NoError(t, c.Logout(ctx))
	select {
	case <-secondClosed:
		require.NoError(t, ctx.Err())
	case <-time.After(3 * time.Second):
		t.Fatal("logout did not cancel the SSE request")
	}
	require.Eventually(t, func() bool { return !c.SessionState().Authenticated }, time.Second, time.Millisecond)
}

func TestSessionStreamForwardsDocumentRoutingMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/login" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"accessToken":"private-token","user":{"id":"user-id"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: document-changed\ndata: {\"documentId\":\"doc-1\",\"documentKind\":\"incoming_letter\",\"resource\":\"controls\",\"visibilityChanged\":true,\"revision\":999,\"token\":\"must-not-forward\"}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	c, err := NewWithOptions(srv.URL, Options{AllowInsecureHTTP: true})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan LiveEvent, 1)
	c.ConfigureEvents(ctx, func(event LiveEvent) { events <- event })
	_, err = c.Login(ctx, "user", "password")
	require.NoError(t, err)
	select {
	case event := <-events:
		require.Equal(t, LiveEvent{Topic: "document-changed", DocumentID: "doc-1", DocumentKind: "incoming_letter", Resource: "controls", VisibilityChanged: true, Revision: c.SessionState().Revision}, event)
	case <-time.After(time.Second):
		t.Fatal("missing document change")
	}
}
