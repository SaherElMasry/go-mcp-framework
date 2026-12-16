package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/SaherElMasry/go-mcp-framework/backend"
	"github.com/SaherElMasry/go-mcp-framework/protocol"
)

func TestToolExecutionIntegration(t *testing.T) {
	// 1. Create a real backend.
	b := backend.NewBaseBackend("integration-test")

	// 2. Register a real tool and its handler.
	tool := backend.ToolDefinition{
		Name:        "echo",
		Description: "Returns the supplied message",
		Parameters: []backend.Parameter{
			{
				Name:        "message",
				Description: "Message to return",
				Type:        "string",
				Required:    true,
			},
		},
	}

	var handlerCalled bool

	b.RegisterTool(tool, func(
		ctx context.Context,
		args map[string]interface{},
	) (interface{}, error) {
		handlerCalled = true

		message, ok := args["message"].(string)
		if !ok {
			t.Fatalf("expected message to be a string, got %T", args["message"])
		}

		return map[string]interface{}{
			"message": message,
		}, nil
	})

	// 3. Create the real protocol handler.
	h := protocol.NewHandler(b, nil)

	// 4. Build a JSON-RPC tools/call request.
	request := protocol.Request{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name": "echo",
			"arguments": map[string]interface{}{
				"message": "Hello from integration test",
			},
		},
	}

	requestBytes, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// 5. Execute the request through the protocol handler.
	responseBytes, err := h.Handle(
		context.Background(),
		requestBytes,
		"integration-test",
	)
	if err != nil {
		t.Fatalf("handler returned unexpected error: %v", err)
	}

	// 6. Decode the JSON-RPC response.
	var response protocol.Response

	if err := json.Unmarshal(responseBytes, &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	// 7. Validate the JSON-RPC envelope.
	if response.JSONRPC != "2.0" {
		t.Fatalf("expected JSON-RPC version 2.0, got %q", response.JSONRPC)
	}

	if response.ID != float64(1) {
		t.Fatalf("expected response ID 1, got %v", response.ID)
	}

	if response.Error != nil {
		t.Fatalf(
			"expected successful response, got protocol error: %v",
			response.Error,
		)
	}

	// 8. Validate that the actual tool handler was executed.
	if !handlerCalled {
		t.Fatal("expected tool handler to be called")
	}

	// 9. Extract the tool result.
	resultMap, ok := response.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected result to be an object, got %T", response.Result)
	}

	content, ok := resultMap["content"].([]interface{})
	if !ok {
		t.Fatalf("expected content to be an array, got %T", resultMap["content"])
	}

	if len(content) != 1 {
		t.Fatalf("expected 1 content item, got %d", len(content))
	}

	contentItem, ok := content[0].(map[string]interface{})
	if !ok {
		t.Fatalf("expected content item to be an object, got %T", content[0])
	}

	if contentItem["type"] != "text" {
		t.Fatalf("expected content type text, got %v", contentItem["type"])
	}

	resultText, ok := contentItem["text"].(string)
	if !ok {
		t.Fatalf("expected content text to be a string, got %T", contentItem["text"])
	}

	// 10. Decode the actual tool output.
	var toolOutput map[string]string

	if err := json.Unmarshal([]byte(resultText), &toolOutput); err != nil {
		t.Fatalf("failed to decode tool output: %v", err)
	}

	if got := toolOutput["message"]; got != "Hello from integration test" {
		t.Fatalf(
			"unexpected tool output: got %q, want %q",
			got,
			"Hello from integration test",
		)
	}
}

func TestUnknownToolIntegration(t *testing.T) {
	// 1. Create a real backend without registering any tools.
	b := backend.NewBaseBackend("integration-test")

	// 2. Create the real protocol handler.
	h := protocol.NewHandler(b, nil)

	// 3. Request a tool that does not exist.
	request := protocol.Request{
		JSONRPC: "2.0",
		ID:      42,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "nonexistent-tool",
			"arguments": map[string]interface{}{},
		},
	}

	requestBytes, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// 4. Execute the request.
	responseBytes, err := h.Handle(
		context.Background(),
		requestBytes,
		"integration-test",
	)
	if err != nil {
		t.Fatalf("handler returned unexpected Go error: %v", err)
	}

	// 5. Decode the JSON-RPC response.
	var response protocol.Response

	if err := json.Unmarshal(responseBytes, &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	// 6. Validate the JSON-RPC envelope.
	if response.JSONRPC != "2.0" {
		t.Fatalf("expected JSON-RPC version 2.0, got %q", response.JSONRPC)
	}

	if response.ID != float64(42) {
		t.Fatalf("expected response ID 42, got %v", response.ID)
	}

	// 7. A missing tool must produce a protocol error.
	if response.Error == nil {
		t.Fatal("expected protocol error for an unknown tool")
	}

	if response.Error.Code != protocol.InternalError {
		t.Fatalf(
			"expected error code %d, got %d",
			protocol.InternalError,
			response.Error.Code,
		)
	}

	if response.Error.Message != "Internal error" {
		t.Fatalf(
			"expected error message %q, got %q",
			"Internal error",
			response.Error.Message,
		)
	}

	// 8. An error response must not contain a successful result.
	if response.Result != nil {
		t.Fatalf("expected nil result, got %v", response.Result)
	}
}

func TestToolHandlerFailureIntegration(t *testing.T) {
	// 1. Create a real backend.
	b := backend.NewBaseBackend("integration-test")

	// 2. Register a tool whose handler deliberately fails.
	tool := backend.ToolDefinition{
		Name:        "unstable",
		Description: "A tool that always fails",
	}

	var handlerCalled bool

	b.RegisterTool(tool, func(
		ctx context.Context,
		args map[string]interface{},
	) (interface{}, error) {
		handlerCalled = true
		return nil, fmt.Errorf("simulated tool execution failure")
	})

	// 3. Create the real protocol handler.
	h := protocol.NewHandler(b, nil)

	// 4. Build the request.
	request := protocol.Request{
		JSONRPC: "2.0",
		ID:      43,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      "unstable",
			"arguments": map[string]interface{}{},
		},
	}

	requestBytes, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// 5. Execute the request.
	responseBytes, err := h.Handle(
		context.Background(),
		requestBytes,
		"integration-test",
	)

	// A tool execution failure should be represented
	// in the JSON-RPC response, not as a Go error.
	if err != nil {
		t.Fatalf("expected protocol response, got Go error: %v", err)
	}

	// 6. Decode the response.
	var response protocol.Response

	if err := json.Unmarshal(responseBytes, &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	// 7. Validate the response.
	if response.JSONRPC != "2.0" {
		t.Fatalf("expected JSON-RPC version 2.0, got %q", response.JSONRPC)
	}

	if response.ID != float64(43) {
		t.Fatalf("expected response ID 43, got %v", response.ID)
	}

	if !handlerCalled {
		t.Fatal("expected tool handler to be executed")
	}

	if response.Error == nil {
		t.Fatal("expected protocol error after tool execution failure")
	}

	if response.Error.Code != protocol.InternalError {
		t.Fatalf(
			"expected error code %d, got %d",
			protocol.InternalError,
			response.Error.Code,
		)
	}

	if response.Error.Message != "Internal error" {
		t.Fatalf(
			"expected error message %q, got %q",
			"Internal error",
			response.Error.Message,
		)
	}

	if response.Result != nil {
		t.Fatalf("expected nil result, got %v", response.Result)
	}
}
