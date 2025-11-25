package jarvis

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	genai "github.com/google/generative-ai-go/genai"
	"github.com/google/uuid"
)

// MemoryType represents the category of memory
type MemoryType string

const (
	MemoryTypeProfile  MemoryType = "profile"
	MemoryTypeInterests MemoryType = "interests"
	MemoryTypeFacts    MemoryType = "facts"
	MemoryTypeContext  MemoryType = "context"
)

// Memory represents a single memory item
type Memory struct {
	ID        string                 `json:"id"`
	Type      MemoryType             `json:"type"`
	Content   string                 `json:"content"`
	Timestamp string                 `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata"`
}

// MemoryStore defines the interface for memory storage operations
type MemoryStore interface {
	// Save adds a new memory to the store
	Save(memory *Memory) error
	
	// GetAll retrieves all memories from the store
	GetAll() ([]*Memory, error)
	
	// GetByType retrieves memories of a specific type
	GetByType(memoryType MemoryType) ([]*Memory, error)
	
	// Delete removes a memory by ID
	Delete(id string) error
	
	// Close closes any open resources
	Close() error
}

// JSONMemoryStore implements MemoryStore using a JSON file
type JSONMemoryStore struct {
	filepath string
	mutex    sync.RWMutex
}

// MemoryCollection represents the JSON structure
type MemoryCollection struct {
	Memories []*Memory `json:"memories"`
}

// NewJSONMemoryStore creates a new JSON-based memory store
func NewJSONMemoryStore(filepath string) (*JSONMemoryStore, error) {
	store := &JSONMemoryStore{
		filepath: filepath,
	}
	
	// Create the file if it doesn't exist
	if _, err := os.Stat(filepath); os.IsNotExist(err) {
		collection := &MemoryCollection{
			Memories: []*Memory{},
		}
		data, err := json.MarshalIndent(collection, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("failed to marshal initial data: %w", err)
		}
		if err := os.WriteFile(filepath, data, 0644); err != nil {
			return nil, fmt.Errorf("failed to create memory file: %w", err)
		}
	}
	
	return store, nil
}

// Save adds a new memory to the store
func (s *JSONMemoryStore) Save(memory *Memory) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	
	// Generate ID if not provided
	if memory.ID == "" {
		memory.ID = uuid.New().String()
	}
	
	// Set timestamp if not provided
	if memory.Timestamp == "" {
		memory.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	
	// Initialize metadata if nil
	if memory.Metadata == nil {
		memory.Metadata = make(map[string]interface{})
	}
	
	// Read existing memories
	collection, err := s.readCollection()
	if err != nil {
		return fmt.Errorf("failed to read existing memories: %w", err)
	}
	
	// Check for duplicates (same content and type)
	for _, existing := range collection.Memories {
		if existing.Content == memory.Content && existing.Type == memory.Type {
			// Memory already exists, skip saving
			return nil
		}
	}
	
	// Add new memory
	collection.Memories = append(collection.Memories, memory)
	
	// Write back to file
	return s.writeCollection(collection)
}

// GetAll retrieves all memories from the store
func (s *JSONMemoryStore) GetAll() ([]*Memory, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	
	collection, err := s.readCollection()
	if err != nil {
		return nil, err
	}
	
	return collection.Memories, nil
}

// GetByType retrieves memories of a specific type
func (s *JSONMemoryStore) GetByType(memoryType MemoryType) ([]*Memory, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	
	collection, err := s.readCollection()
	if err != nil {
		return nil, err
	}
	
	var filtered []*Memory
	for _, memory := range collection.Memories {
		if memory.Type == memoryType {
			filtered = append(filtered, memory)
		}
	}
	
	return filtered, nil
}

// Delete removes a memory by ID
func (s *JSONMemoryStore) Delete(id string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	
	collection, err := s.readCollection()
	if err != nil {
		return err
	}
	
	// Filter out the memory with the given ID
	filtered := make([]*Memory, 0)
	for _, memory := range collection.Memories {
		if memory.ID != id {
			filtered = append(filtered, memory)
		}
	}
	
	collection.Memories = filtered
	return s.writeCollection(collection)
}

// Close closes any open resources (no-op for JSON store)
func (s *JSONMemoryStore) Close() error {
	return nil
}

// readCollection reads the memory collection from the JSON file
func (s *JSONMemoryStore) readCollection() (*MemoryCollection, error) {
	data, err := os.ReadFile(s.filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read memory file: %w", err)
	}
	
	var collection MemoryCollection
	if err := json.Unmarshal(data, &collection); err != nil {
		return nil, fmt.Errorf("failed to unmarshal memory data: %w", err)
	}
	
	return &collection, nil
}

// writeCollection writes the memory collection to the JSON file
func (s *JSONMemoryStore) writeCollection(collection *MemoryCollection) error {
	data, err := json.MarshalIndent(collection, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal memory data: %w", err)
	}
	
	if err := os.WriteFile(s.filepath, data, 0644); err != nil {
		return fmt.Errorf("failed to write memory file: %w", err)
	}
	
	return nil
}

// ExtractedMemory represents a memory extracted by the LLM
type ExtractedMemory struct {
	Type     string `json:"type"`
	Content  string `json:"content"`
	Confidence string `json:"confidence"`
}

// ExtractMemoriesFromConversation analyzes a conversation and extracts memories using Gemini
func ExtractMemoriesFromConversation(geminiClient *genai.Client, userMessage, assistantResponse string) ([]*Memory, error) {
	if geminiClient == nil {
		return nil, fmt.Errorf("gemini client is nil")
	}

	ctx := context.Background()
	model := geminiClient.GenerativeModel("gemini-2.5-flash")

	prompt := fmt.Sprintf(`You are a memory extraction system. Analyze the following conversation and extract important information that should be remembered about the user.

Conversation:
User: %s
Assistant: %s

Extract memories and categorize them into one of these types:
- "profile": Personal information about the user (name, location, occupation, background, etc.)
- "interests": User's interests, hobbies, preferences, likes/dislikes
- "facts": Important facts the user shared or learned
- "context": Important conversation context or topics discussed

Return ONLY a valid JSON array of memories in this exact format, nothing else:
[
  {"type": "profile", "content": "User is based in California", "confidence": "high"},
  {"type": "interests", "content": "User is interested in machine learning", "confidence": "high"}
]

If there are no significant memories to extract, return an empty array: []

JSON array:`, userMessage, assistantResponse)

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("failed to generate content: %w", err)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return []*Memory{}, nil
	}

	// Extract the text response
	text, ok := resp.Candidates[0].Content.Parts[0].(genai.Text)
	if !ok {
		return []*Memory{}, nil
	}

	responseText := string(text)
	
	// Clean up the response - remove markdown code blocks if present
	responseText = strings.TrimSpace(responseText)
	responseText = strings.TrimPrefix(responseText, "```json")
	responseText = strings.TrimPrefix(responseText, "```")
	responseText = strings.TrimSuffix(responseText, "```")
	responseText = strings.TrimSpace(responseText)

	// Parse the JSON response
	var extractedMemories []ExtractedMemory
	if err := json.Unmarshal([]byte(responseText), &extractedMemories); err != nil {
		log.Printf("Failed to parse memory extraction response: %v\nResponse: %s", err, responseText)
		return []*Memory{}, nil
	}

	// Convert to Memory objects
	memories := make([]*Memory, 0, len(extractedMemories))
	for _, extracted := range extractedMemories {
		if extracted.Content == "" {
			continue
		}

		memory := &Memory{
			ID:        uuid.New().String(),
			Type:      MemoryType(extracted.Type),
			Content:   extracted.Content,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Metadata: map[string]interface{}{
				"source":     "chat",
				"confidence": extracted.Confidence,
			},
		}
		memories = append(memories, memory)
	}

	return memories, nil
}

// RetrieveRelevantMemories uses Gemini to filter memories by relevance to the current query
func RetrieveRelevantMemories(geminiClient *genai.Client, allMemories []*Memory, currentQuery string) ([]*Memory, error) {
	if geminiClient == nil || len(allMemories) == 0 {
		return []*Memory{}, nil
	}

	ctx := context.Background()
	model := geminiClient.GenerativeModel("gemini-2.5-flash")

	// Build a summary of all memories with their IDs
	memorySummary := "Available memories:\n"
	for i, mem := range allMemories {
		memorySummary += fmt.Sprintf("%d. [%s] %s\n", i, mem.Type, mem.Content)
	}

	prompt := fmt.Sprintf(`You are a memory relevance filter. Given the user's current query and a list of stored memories, determine which memories are relevant to include in the conversation context.

Current user query: "%s"

%s

Return ONLY a JSON array of relevant memory indices (0-based), nothing else. If no memories are relevant, return an empty array [].

Example: [0, 2, 5]

JSON array:`, currentQuery, memorySummary)

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		log.Printf("Failed to retrieve relevant memories: %v", err)
		// Return all memories on error to ensure context is available
		return allMemories, nil
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return []*Memory{}, nil
	}

	// Extract the text response
	text, ok := resp.Candidates[0].Content.Parts[0].(genai.Text)
	if !ok {
		return []*Memory{}, nil
	}

	responseText := strings.TrimSpace(string(text))
	
	// Clean up the response
	responseText = strings.TrimPrefix(responseText, "```json")
	responseText = strings.TrimPrefix(responseText, "```")
	responseText = strings.TrimSuffix(responseText, "```")
	responseText = strings.TrimSpace(responseText)

	// Parse the JSON response
	var relevantIndices []int
	if err := json.Unmarshal([]byte(responseText), &relevantIndices); err != nil {
		log.Printf("Failed to parse relevant memories response: %v\nResponse: %s", err, responseText)
		// Return all memories on parse error
		return allMemories, nil
	}

	// Filter memories by indices
	relevantMemories := make([]*Memory, 0)
	for _, idx := range relevantIndices {
		if idx >= 0 && idx < len(allMemories) {
			relevantMemories = append(relevantMemories, allMemories[idx])
		}
	}

	return relevantMemories, nil
}

