package jarvis

import (
	"fmt"
	"log"
	"strings"
)

// Jarvis is the main struct that keeps track of chat history with Gemini.
type Jarvis struct {
	gemini      *Gemini
	history     []string
	memoryStore MemoryStore
}

// Start initializes a new Jarvis instance.
func Start() *Jarvis {
	return StartWithMemoryStore(nil)
}

// StartWithMemoryStore initializes a new Jarvis instance with a memory store.
func StartWithMemoryStore(store MemoryStore) *Jarvis {
	return &Jarvis{
		gemini:      NewGemini(),
		history:     []string{},
		memoryStore: store,
	}
}

// Chat sends a message to Gemini and appends the response to the history.
// It automatically retrieves relevant memories, injects them as context,
// and extracts new memories from the conversation.
func (j *Jarvis) Chat(message string) (string, error) {
	var memoryContext string
	
	// Step 1: Retrieve relevant memories if memory store is available
	if j.memoryStore != nil && j.gemini.GetClient() != nil {
		allMemories, err := j.memoryStore.GetAll()
		if err != nil {
			log.Printf("Warning: Failed to retrieve memories: %v", err)
		} else if len(allMemories) > 0 {
			var relevantMemories []*Memory
			
			// Only filter by relevance if we have many memories (> 50)
			// For reasonable sets, include all memories to avoid extra API call
			// This trades slightly larger context for much faster response time
			if len(allMemories) <= 50 {
				relevantMemories = allMemories
			} else {
				// Filter memories by relevance for large memory sets
				relevantMemories, err = RetrieveRelevantMemories(j.gemini.GetClient(), allMemories, message)
				if err != nil {
					log.Printf("Warning: Failed to filter relevant memories: %v", err)
					relevantMemories = allMemories // Use all memories on error
				}
			}
			
			// Build memory context string
			if len(relevantMemories) > 0 {
				memoryContext = buildMemoryContext(relevantMemories)
			}
		}
	}
	
	// Step 2: Send message with memory context
	var response string
	var err error
	if memoryContext != "" {
		response, err = j.gemini.ChatWithContext(j.history, message, memoryContext)
	} else {
		response, err = j.gemini.Chat(j.history, message)
	}
	
	if err != nil {
		return "", err
	}
	
	// Step 3: Append to history
	j.history = append(j.history, message, response)
	
	// Step 4: Extract and save new memories (async-like, but still blocking for reliability)
	if j.memoryStore != nil && j.gemini.GetClient() != nil {
		go func() {
			extractedMemories, err := ExtractMemoriesFromConversation(j.gemini.GetClient(), message, response)
			if err != nil {
				log.Printf("Warning: Failed to extract memories: %v", err)
				return
			}
			
			// Save each extracted memory
			for _, memory := range extractedMemories {
				if err := j.memoryStore.Save(memory); err != nil {
					log.Printf("Warning: Failed to save memory: %v", err)
				} else {
					log.Printf("Saved memory [%s]: %s", memory.Type, memory.Content)
				}
			}
		}()
	}
	
	return response, nil
}

// buildMemoryContext creates a formatted context string from memories
func buildMemoryContext(memories []*Memory) string {
	if len(memories) == 0 {
		return ""
	}
	
	var sb strings.Builder
	sb.WriteString("Relevant information about the user:\n\n")
	
	// Group memories by type
	profileMemories := make([]*Memory, 0)
	interestMemories := make([]*Memory, 0)
	factMemories := make([]*Memory, 0)
	contextMemories := make([]*Memory, 0)
	
	for _, mem := range memories {
		switch mem.Type {
		case MemoryTypeProfile:
			profileMemories = append(profileMemories, mem)
		case MemoryTypeInterests:
			interestMemories = append(interestMemories, mem)
		case MemoryTypeFacts:
			factMemories = append(factMemories, mem)
		case MemoryTypeContext:
			contextMemories = append(contextMemories, mem)
		}
	}
	
	// Format by type
	if len(profileMemories) > 0 {
		sb.WriteString("Profile:\n")
		for _, mem := range profileMemories {
			sb.WriteString(fmt.Sprintf("- %s\n", mem.Content))
		}
		sb.WriteString("\n")
	}
	
	if len(interestMemories) > 0 {
		sb.WriteString("Interests:\n")
		for _, mem := range interestMemories {
			sb.WriteString(fmt.Sprintf("- %s\n", mem.Content))
		}
		sb.WriteString("\n")
	}
	
	if len(factMemories) > 0 {
		sb.WriteString("Facts:\n")
		for _, mem := range factMemories {
			sb.WriteString(fmt.Sprintf("- %s\n", mem.Content))
		}
		sb.WriteString("\n")
	}
	
	if len(contextMemories) > 0 {
		sb.WriteString("Context:\n")
		for _, mem := range contextMemories {
			sb.WriteString(fmt.Sprintf("- %s\n", mem.Content))
		}
		sb.WriteString("\n")
	}
	
	sb.WriteString("Use this information to provide personalized and contextually aware responses.")
	
	return sb.String()
}
