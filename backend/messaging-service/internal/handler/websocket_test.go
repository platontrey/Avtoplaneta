package handler

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestWebSocketHubRegisterUnregister(t *testing.T) {
	hub := NewHub()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = hub.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()

	time.Sleep(50 * time.Millisecond)

	client := &Client{
		UserID: 42,
		Conn:   nil,
		Send:   make(chan []byte, 10),
	}

	hub.register <- client
	time.Sleep(50 * time.Millisecond)

	hub.mu.RLock()
	conns, ok := hub.clients[42]
	hub.mu.RUnlock()

	if !ok || !conns[client] {
		t.Error("Client was not registered in the Hub")
	}

	hub.unregister <- client
	time.Sleep(50 * time.Millisecond)

	hub.mu.RLock()
	_, ok = hub.clients[42]
	hub.mu.RUnlock()

	if ok {
		t.Error("Client was not removed from the Hub")
	}
}

func TestWebSocketBroadcast(t *testing.T) {
	hub := NewHub()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = hub.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()

	c1 := &Client{
		UserID: 101,
		Conn:   nil,
		Send:   make(chan []byte, 10),
	}
	c2 := &Client{
		UserID: 102,
		Conn:   nil,
		Send:   make(chan []byte, 10),
	}

	hub.register <- c1
	hub.register <- c2
	time.Sleep(50 * time.Millisecond)

	msg := BroadcastMessage{
		Participants: []int64{101, 102, 103},
		Payload: map[string]string{
			"message": "hello",
		},
	}

	hub.broadcast <- msg
	time.Sleep(50 * time.Millisecond)

	select {
	case payloadBytes := <-c1.Send:
		var payload map[string]string
		err := json.Unmarshal(payloadBytes, &payload)
		if err != nil || payload["message"] != "hello" {
			t.Errorf("Client 1 did not receive the correct broadcast payload: %v", err)
		}
	default:
		t.Error("Client 1 did not receive the broadcast message")
	}

	select {
	case payloadBytes := <-c2.Send:
		var payload map[string]string
		err := json.Unmarshal(payloadBytes, &payload)
		if err != nil || payload["message"] != "hello" {
			t.Errorf("Client 2 did not receive the correct broadcast payload: %v", err)
		}
	default:
		t.Error("Client 2 did not receive the broadcast message")
	}

	hub.unregister <- c1
	hub.unregister <- c2
	time.Sleep(50 * time.Millisecond)
}
