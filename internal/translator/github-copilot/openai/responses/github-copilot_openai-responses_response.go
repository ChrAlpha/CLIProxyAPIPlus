package responses

import (
	"bytes"
	"context"
	"fmt"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// ConvertGitHubCopilotResponseToOpenAIResponses converts GitHub Copilot streaming responses
// to OpenAI Responses SSE events with proper instruction injection.
//
// GitHub Copilot returns responses in OpenAI Responses API format, but we need to:
// - Inject the original instructions back into response events
// - Ensure proper SSE formatting
func ConvertGitHubCopilotResponseToOpenAIResponses(ctx context.Context, modelName string, originalRequestRawJSON, requestRawJSON, rawJSON []byte, param *any) []string {
	if bytes.HasPrefix(rawJSON, []byte("data:")) {
		rawJSON = bytes.TrimSpace(rawJSON[5:])

		// Handle [DONE] marker
		if bytes.Equal(rawJSON, []byte("[DONE]")) {
			return []string{"data: [DONE]"}
		}

		if typeResult := gjson.GetBytes(rawJSON, "type"); typeResult.Exists() {
			typeStr := typeResult.String()
			// Inject instructions into response events that contain the response object
			if typeStr == "response.created" || typeStr == "response.in_progress" || typeStr == "response.completed" {
				if gjson.GetBytes(rawJSON, "response.instructions").Exists() {
					instructions := selectInstructions(originalRequestRawJSON, requestRawJSON)
					rawJSON, _ = sjson.SetBytes(rawJSON, "response.instructions", instructions)
				}
			}
		}

		out := fmt.Sprintf("data: %s", string(rawJSON))
		return []string{out}
	}

	// Handle non-data prefixed lines (empty lines, event lines, etc.)
	return []string{string(rawJSON)}
}

// ConvertGitHubCopilotResponseToOpenAIResponsesNonStream builds a single Responses JSON
// from a non-streaming GitHub Copilot response.
func ConvertGitHubCopilotResponseToOpenAIResponsesNonStream(_ context.Context, modelName string, originalRequestRawJSON, requestRawJSON, rawJSON []byte, _ *any) string {
	rootResult := gjson.ParseBytes(rawJSON)

	// For non-stream, GitHub Copilot may return the complete response.completed event
	// or the response object directly
	if rootResult.Get("type").String() == "response.completed" {
		responseResult := rootResult.Get("response")
		template := responseResult.Raw
		if responseResult.Get("instructions").Exists() {
			template, _ = sjson.Set(template, "instructions", selectInstructions(originalRequestRawJSON, requestRawJSON))
		}
		return template
	}

	// If it's a direct response object
	if rootResult.Get("instructions").Exists() {
		template := string(rawJSON)
		template, _ = sjson.Set(template, "instructions", selectInstructions(originalRequestRawJSON, requestRawJSON))
		return template
	}

	return string(rawJSON)
}

// selectInstructions chooses the appropriate instructions value from the request.
// Prefers the original request instructions, falls back to translated request.
func selectInstructions(originalRequestRawJSON, requestRawJSON []byte) string {
	// First try original request
	if instr := gjson.GetBytes(originalRequestRawJSON, "instructions"); instr.Exists() && instr.String() != "" {
		return instr.String()
	}
	// Fall back to translated request
	if instr := gjson.GetBytes(requestRawJSON, "instructions"); instr.Exists() && instr.String() != "" {
		return instr.String()
	}
	return ""
}
