package control

import "encoding/json"

type Message struct {
	Type string `json:"type"`

	Cancel *CancelMessage `json:"cancel,omitempty"`
	Hello  *HelloMessage  `json:"hello,omitempty"`
	Task   *TaskMessage   `json:"task,omitempty"`
	Update *UpdateMessage `json:"update,omitempty"`
	Ping   *PingMessage   `json:"ping,omitempty"`
}

type CancelMessage struct {
	TaskID string `json:"task_id"`
}

type HelloMessage struct {
	AgentID      string   `json:"agent_id"`
	SessionID    string   `json:"session_id"`
	Version      string   `json:"version"`
	Capabilities []string `json:"capabilities"`
}

type TaskMessage struct {
	TaskID     string         `json:"task_id"`
	TaskType   string         `json:"task_type"`
	Deadline   string         `json:"deadline"`
	RawPayload map[string]any `json:"payload"`
}

// Keep the plugin-owned argument opaque. Decoding nested plugin data
// into interface values expands them in memory and rounds large integers.
func (t *TaskMessage) UnmarshalJSON(data []byte) error {
	type envelope TaskMessage
	var wire struct {
		envelope
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*t = TaskMessage(wire.envelope)
	if len(wire.Payload) == 0 {
		return nil
	}
	if t.TaskType != TaskTypePluginCall {
		return json.Unmarshal(wire.Payload, &t.RawPayload)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(wire.Payload, &fields); err != nil {
		return err
	}
	t.RawPayload = make(map[string]any, len(fields))
	for key, raw := range fields {
		if key == "payload" {
			t.RawPayload[key] = raw
			continue
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		t.RawPayload[key] = value
	}
	return nil
}

type UpdateMessage struct {
	TaskID string         `json:"task_id"`
	State  string         `json:"state"`
	Result map[string]any `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
}

type PingMessage struct {
	SentAt string `json:"sent_at"`
}
