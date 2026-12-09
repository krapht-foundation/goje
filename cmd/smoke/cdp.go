//go:build !wasm

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// cdp is a connection to a browser over the Chrome DevTools Protocol. Calls made after attach
// go to the attached page. A message from the browser is either the answer to a call, matched by
// its id, or an event, which goes to onEvent on the reading goroutine.
type cdp struct {
	conn    *wsConn
	onEvent func(method string, params json.RawMessage)

	mu      sync.Mutex
	next    int
	pending map[int]chan reply
	session string
	err     error // Why the connection ended, once it has.
}

type reply struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func newCDP(conn *wsConn, onEvent func(string, json.RawMessage)) *cdp {
	c := &cdp{conn: conn, onEvent: onEvent, pending: map[int]chan reply{}}
	go c.readLoop()
	return c
}

func (c *cdp) readLoop() {
	var err error
	for err == nil {
		var data []byte
		if data, err = c.conn.read(); err != nil {
			break
		}
		var m struct {
			reply
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err = json.Unmarshal(data, &m); err != nil {
			break
		}
		if m.Method != "" {
			c.onEvent(m.Method, m.Params)
			continue
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- m.reply
		}
	}
	if errors.Is(err, io.EOF) {
		err = errors.New("the browser closed the connection, so it probably crashed")
	}
	c.mu.Lock()
	c.err = err
	for id, ch := range c.pending {
		delete(c.pending, id)
		close(ch)
	}
	c.mu.Unlock()
}

// call sends a command and decodes the answer's result into out, unless out is nil.
func (c *cdp) call(ctx context.Context, method string, params, out any) error {
	c.mu.Lock()
	if c.err != nil {
		defer c.mu.Unlock()
		return c.err
	}
	c.next++
	id := c.next
	ch := make(chan reply, 1)
	c.pending[id] = ch
	session := c.session
	c.mu.Unlock()
	msg := map[string]any{"id": id, "method": method, "params": params}
	if session != "" {
		msg["sessionId"] = session
	}
	data, err := json.Marshal(msg)
	if err == nil {
		err = c.conn.writeText(data)
	}
	if err != nil {
		return err
	}
	select {
	case r, ok := <-ch:
		switch {
		case !ok:
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.err
		case r.Error != nil:
			return fmt.Errorf("%s: %s", method, r.Error.Message)
		case out != nil:
			return decode(method, r.Result, out)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

// attach opens a blank page and routes later calls to it.
func (c *cdp) attach(ctx context.Context) error {
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := c.call(
		ctx,
		"Target.createTarget",
		map[string]any{"url": "about:blank"},
		&target,
	); err != nil {
		return err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	err := c.call(
		ctx,
		"Target.attachToTarget",
		map[string]any{"targetId": target.TargetID, "flatten": true},
		&attached,
	)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.session = attached.SessionID
	c.mu.Unlock()
	return nil
}

// evaluate runs an expression in the page and returns its JSON value. A thrown exception is an
// error with the exception's text.
func (c *cdp) evaluate(ctx context.Context, expression string, out any) error {
	var r struct {
		Result  struct{ Value json.RawMessage }
		Details *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	err := c.call(
		ctx,
		"Runtime.evaluate",
		map[string]any{"expression": expression, "returnByValue": true},
		&r,
	)
	switch {
	case err != nil:
		return err
	case r.Details != nil:
		text, _, _ := strings.Cut(r.Details.Exception.Description, "\n")
		return fmt.Errorf("the page threw: %s %s", r.Details.Text, text)
	case out != nil:
		return decode("Runtime.evaluate", r.Result.Value, out)
	}
	return nil
}

func decode(method string, data json.RawMessage, out any) error {
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s: read the answer: %w", method, err)
	}
	return nil
}

// consoleErrors collects what the page reports as errors: console.error calls, uncaught
// exceptions, and the browser's own error log entries, such as a failed request.
type consoleErrors struct {
	mu   sync.Mutex
	list []string
}

func (e *consoleErrors) add(s string) {
	e.mu.Lock()
	e.list = append(e.list, s)
	e.mu.Unlock()
}

func (e *consoleErrors) all() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.list...)
}

// onEvent files the events that count as errors.
func (e *consoleErrors) onEvent(method string, params json.RawMessage) {
	switch method {
	case "Runtime.consoleAPICalled":
		var p struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		if json.Unmarshal(params, &p) != nil || p.Type != "error" {
			return
		}
		parts := make([]string, len(p.Args))
		for i, a := range p.Args {
			parts[i] = a.Description
			if a.Value != nil {
				parts[i] = fmt.Sprint(a.Value)
			}
		}
		e.add("console.error: " + strings.Join(parts, " "))
	case "Runtime.exceptionThrown":
		var p struct {
			Details struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(params, &p) == nil {
			text, _, _ := strings.Cut(p.Details.Exception.Description, "\n")
			e.add("uncaught: " + p.Details.Text + " " + text)
		}
	case "Log.entryAdded":
		var p struct {
			Entry struct{ Level, Text, URL string }
		}
		if json.Unmarshal(params, &p) == nil && p.Entry.Level == "error" {
			e.add("log: " + p.Entry.Text + " " + p.Entry.URL)
		}
	}
}
