package sessionruntime

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"
)

type copilotForm struct {
	SessionID string `json:"sessionId"`
	Mode      string `json:"mode"`
	Message   string `json:"message"`
	Schema    struct {
		Properties map[string]copilotField `json:"properties"`
	} `json:"requestedSchema"`
}

type copilotChoice struct {
	Value string `json:"const"`
	Title string `json:"title"`
}

type copilotField struct {
	Type        string          `json:"type"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Enum        []string        `json:"enum"`
	EnumNames   []string        `json:"enumNames"`
	OneOf       []copilotChoice `json:"oneOf"`
	AnyOf       []copilotChoice `json:"anyOf"`
	Items       *copilotField   `json:"items"`
}

func (f copilotField) options() []InputOption {
	if f.Items != nil {
		return f.Items.options()
	}
	if f.Type == "boolean" {
		return []InputOption{{Label: "true"}, {Label: "false"}}
	}
	var options []InputOption
	for i, value := range f.Enum {
		option := InputOption{Label: value}
		if i < len(f.EnumNames) {
			option.Description = f.EnumNames[i]
		}
		options = append(options, option)
	}
	for _, choice := range slices.Concat(f.OneOf, f.AnyOf) {
		options = append(options, InputOption{Label: choice.Value, Description: choice.Title})
	}
	return options
}

func (p *CopilotProvider) handleRequest(msg copilotMessage) {
	p.mu.Lock()
	ctx, sink, sessionID := p.turn, p.sink, p.sessionID
	p.mu.Unlock()
	// The prompt can be cancelled while the client is answering a question.
	go func() {
		reply := map[string]any{"jsonrpc": "2.0", "id": msg.ID}
		var form copilotForm
		switch {
		case msg.Method != "elicitation/create":
			reply["error"] = map[string]any{"code": -32601, "message": "Unsupported Copilot request"}
		case json.Unmarshal(msg.Params, &form) != nil || form.Mode != "form" || len(form.Schema.Properties) == 0:
			reply["result"] = map[string]string{"action": "decline"}
		case ctx == nil || form.SessionID != sessionID:
			reply["result"] = map[string]string{"action": "cancel"}
		default:
			reply["result"] = form.ask(ctx, sink)
		}
		if p.write(reply) != nil {
			p.cancel()
		}
	}()
}

func (f copilotForm) ask(ctx context.Context, sink EventSink) map[string]any {
	var request InputRequest
	for _, id := range slices.Sorted(maps.Keys(f.Schema.Properties)) {
		field := f.Schema.Properties[id]
		question := f.Message
		if field.Description != "" {
			question += "\n" + field.Description
		}
		request.Questions = append(request.Questions, InputQuestion{
			ID: id, Header: cmp.Or(field.Title, id), Question: question,
			Options: field.options(), MultiSelect: field.Type == "array",
		})
	}
	answers, err := sink.RequestInput(ctx, request)
	if err != nil {
		return map[string]any{"action": "cancel"}
	}
	content := map[string]any{}
	for id, values := range answers {
		switch {
		case f.Schema.Properties[id].Type == "array":
			content[id] = values
		case len(values) == 0:
			continue
		case f.Schema.Properties[id].Type == "boolean" && (values[0] == "true" || values[0] == "false"):
			content[id] = values[0] == "true"
		default:
			content[id] = values[0]
		}
	}
	return map[string]any{"action": "accept", "content": content}
}
