// Package acp drives agents that speak the Agent Client Protocol (https://agentclientprotocol.com):
// JSON-RPC 2.0, one message per line, over the agent's standard input and output.
package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"sync"
)

const (
	methodNotFound = -32601
	// An agent may send a whole file in one message.
	maxMessageBytes = 16 << 20
)

var errClosed = errors.New("the agent stopped")

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (failure *rpcError) Error() string { return "the agent answered: " + failure.Message }

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// handler receives what the agent sends on its own. notify runs on the reading goroutine, so everything
// sent before a response has been handled when the call returns; request runs on its own goroutine.
type handler interface {
	notify(method string, params json.RawMessage)
	request(method string, params json.RawMessage) (any, error)
}

type connection struct {
	writeMutex sync.Mutex
	writer     io.Writer

	mutex   sync.Mutex
	nextID  int
	pending map[string]chan rpcMessage
	closed  bool
}

func newConnection(writer io.Writer) *connection {
	return &connection{writer: writer, pending: map[string]chan rpcMessage{}}
}

// read handles the agent's output until it ends; then every waiting call fails.
func (conn *connection) read(reader io.Reader, events handler) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxMessageBytes)
	for scanner.Scan() {
		var message rpcMessage
		if json.Unmarshal(scanner.Bytes(), &message) != nil {
			continue
		}
		switch {
		case message.Method != "" && message.ID != nil:
			go conn.answer(message, events)
		case message.Method != "":
			events.notify(message.Method, message.Params)
		default:
			conn.mutex.Lock()
			waiting := conn.pending[string(message.ID)]
			delete(conn.pending, string(message.ID))
			conn.mutex.Unlock()
			if waiting != nil {
				waiting <- message
			}
		}
	}
	// A line too long for the buffer stops the scanner; drain so the agent is not stuck writing.
	io.Copy(io.Discard, reader)
	conn.mutex.Lock()
	defer conn.mutex.Unlock()
	conn.closed = true
	for id, waiting := range conn.pending {
		delete(conn.pending, id)
		close(waiting)
	}
}

func (conn *connection) answer(message rpcMessage, events handler) {
	reply := rpcMessage{ID: message.ID}
	result, err := events.request(message.Method, message.Params)
	if err == nil {
		reply.Result, err = json.Marshal(result)
	}
	if err != nil {
		var failure *rpcError
		if !errors.As(err, &failure) {
			failure = &rpcError{Code: -32603, Message: err.Error()}
		}
		reply.Error = failure
	}
	conn.write(reply)
}

func (conn *connection) write(message rpcMessage) error {
	message.JSONRPC = "2.0"
	encoded, err := json.Marshal(message)
	if err != nil {
		return err
	}
	conn.writeMutex.Lock()
	defer conn.writeMutex.Unlock()
	if _, err := conn.writer.Write(append(encoded, '\n')); err != nil {
		return errClosed
	}
	return nil
}

func (conn *connection) notify(method string, params any) error {
	encoded, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return conn.write(rpcMessage{Method: method, Params: encoded})
}

// call sends a request and waits for its answer; result may be nil.
func (conn *connection) call(ctx context.Context, method string, params, result any) error {
	wait, err := conn.send(method, params)
	if err != nil {
		return err
	}
	return wait(ctx, result)
}

// send writes a request before returning, so anything written afterwards reaches the agent after it.
func (conn *connection) send(method string, params any) (func(context.Context, any) error, error) {
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	answer := make(chan rpcMessage, 1)
	conn.mutex.Lock()
	if conn.closed {
		conn.mutex.Unlock()
		return nil, errClosed
	}
	conn.nextID++
	id := strconv.Itoa(conn.nextID)
	conn.pending[id] = answer
	conn.mutex.Unlock()
	if err := conn.write(rpcMessage{ID: json.RawMessage(id), Method: method, Params: encoded}); err != nil {
		return nil, err
	}
	return func(ctx context.Context, result any) error { return await(ctx, answer, result) }, nil
}

func await(ctx context.Context, answer chan rpcMessage, result any) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case message, open := <-answer:
		if !open {
			return errClosed
		}
		if message.Error != nil {
			return message.Error
		}
		if result == nil || len(message.Result) == 0 {
			return nil
		}
		return json.Unmarshal(message.Result, result)
	}
}
