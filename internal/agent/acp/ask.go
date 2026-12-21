package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"ducorin/internal/agent"
)

// Ask runs a single prompt in a throwaway temp folder with no project access or session persistence.
func (driver *Agent) Ask(ctx context.Context, prompt, model string) (string, error) {
	tempDir, err := os.MkdirTemp("", "ducorin-commit-msg-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tempDir)

	collector := &textCollector{}
	running, err := driver.start(ctx, tempDir, collector, nil)
	if err != nil {
		return "", err
	}
	defer running.kill()

	var setup sessionSetup
	if err := running.conn.call(ctx, "session/new", sessionParams{Cwd: tempDir, McpServers: []struct{}{}}, &setup); err != nil {
		return "", agent.Refusal(fmt.Sprintf("%s: %v", driver.manifest.Name, err))
	}

	if model != "" {
		options := setup.choices()
		current := options[categoryModel]
		if current.CurrentValue != model {
			if !options.has(categoryModel, model) {
				return "", agent.Refusal(fmt.Sprintf("%s does not offer model %q", driver.manifest.Name, model))
			}
			method, params := "session/set_model", map[string]string{"sessionId": setup.SessionID, "modelId": model}
			if current.ID != "" {
				method, params = "session/set_config_option", map[string]string{"sessionId": setup.SessionID, "configId": current.ID, "value": model}
			}
			if err := running.conn.call(ctx, method, params, nil); err != nil {
				return "", agent.Refusal(fmt.Sprintf("%s: %v", driver.manifest.Name, err))
			}
		}
	}

	wait, err := running.conn.send("session/prompt", promptParams{
		SessionID: setup.SessionID,
		Prompt:    []contentBlock{{Type: "text", Text: prompt}},
	})
	if err != nil {
		return "", err
	}
	if err := wait(ctx, nil); err != nil {
		return "", agent.Refusal(fmt.Sprintf("%s: %v", driver.manifest.Name, err))
	}
	return collector.text(), nil
}

type textCollector struct {
	mutex   sync.Mutex
	builder strings.Builder
}

func (c *textCollector) notify(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var received updateParams
	if json.Unmarshal(params, &received) != nil || received.Update.Kind != "agent_message_chunk" {
		return
	}
	var block contentBlock
	if json.Unmarshal(received.Update.Content, &block) != nil || block.Type != "text" || block.Text == "" {
		return
	}
	c.mutex.Lock()
	c.builder.WriteString(block.Text)
	c.mutex.Unlock()
}

func (c *textCollector) request(method string, _ json.RawMessage) (any, error) {
	if method == "session/request_permission" {
		var denied permissionResult
		denied.Outcome.Outcome = "cancelled"
		return denied, nil
	}
	return nil, &rpcError{Code: methodNotFound, Message: "Ducorin does not handle " + method}
}

func (c *textCollector) text() string {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.builder.String()
}
