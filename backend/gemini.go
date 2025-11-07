package jarvis

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

const NEW_SESSION_EVERY_N_USER_PROMPTS = 2

// Gemini provides methods to interact with the Google Gemini API.
type Gemini struct {
	client *genai.Client
}

// NewGemini creates a new Gemini client using the GEMINI_API_KEY environment variable.
func NewGemini() *Gemini {
	apiKey := os.Getenv("GEMINI_API_KEY")
	ctx := context.Background()
	var client *genai.Client
	if apiKey != "" {
		c, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
		if err == nil {
			client = c
		}
	}
	return &Gemini{client: client}
}

// Chat sends a message along with the previous history to the Gemini API.
// Chat manages a two-step session with AI:
// - User prompts -> AI asks for clarification
// - User provides clarification -> AI responds with final answer
// - Then New session (with existing contexts)
func (g *Gemini) Chat(history []string, message string) (string, error) {
	if g.client == nil {
		return "", errors.New("gemini client not initialized")
	}

	ctx := context.Background()
	cs := g.client.GenerativeModel("gemini-2.5-flash").StartChat()

	prompt := message

	// If this is the 1st prompt in a session, ask for clarification.
	if len(history)%(NEW_SESSION_EVERY_N_USER_PROMPTS*2) == 0 {
		prompt = fmt.Sprintf(`User prompt: %s
			You are an assistant. 
			Before answering, ask one concise clarifying question to better understand the user's intent. 
			Only produce the clarifying question. Do not provide the final answer.`, message)
	}

	// Convert existing history to chat messages.
	for i, h := range history {
		role := "user"
		if i%2 == 1 {
			role = "model"
		}
		cs.History = append(cs.History, &genai.Content{Role: role, Parts: []genai.Part{genai.Text(h)}})
	}

	resp, err := cs.SendMessage(ctx, genai.Text(prompt))
	if err != nil {
		return "", err
	}
	if len(resp.Candidates) == 0 {
		return "", errors.New("no response from gemini")
	}
	if len(resp.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("empty response from gemini")
	}
	if txt, ok := resp.Candidates[0].Content.Parts[0].(genai.Text); ok {
		return string(txt), nil
	}
	return "", errors.New("unexpected response from gemini")
}
