// Package prompts lets a step of a send ask the user something and wait for
// the answer: an untrusted certificate, a prompt variable, a file outside
// the collection. One prompt shows at a time; the others wait in order.
package prompts

import (
	"context"
	"sync"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
)

// answerDeadline is how long a prompt waits before the send fails.
const answerDeadline = 2 * time.Minute

type waiting struct {
	prompt domain.PromptRequestedEvent
	answer chan domain.PromptAnswer
}

// Service holds the prompts waiting for an answer. It is bound to the
// frontend as Prompts.
type Service struct {
	publisher eventbus.Publisher
	deadline  time.Duration

	mutex   sync.Mutex
	pending []*waiting
}

// NewService returns an empty prompt service.
func NewService(publisher eventbus.Publisher) *Service {
	return &Service{publisher: publisher, deadline: answerDeadline}
}

// Ask publishes the prompt and blocks until it is answered, cancelled with
// the send, or the deadline passes.
//
//wails:ignore
func (service *Service) Ask(ctx context.Context, prompt domain.PromptRequestedEvent) (domain.PromptAnswer, error) {
	if prompt.Identifier == "" {
		prompt.Identifier = domain.NewIdentifier()
	}
	if prompt.Details == nil {
		prompt.Details = map[string]string{}
	}
	if prompt.Questions == nil {
		prompt.Questions = []string{}
	}
	if prompt.Choices == nil {
		prompt.Choices = []string{}
	}
	entry := &waiting{prompt: prompt, answer: make(chan domain.PromptAnswer, 1)}
	service.mutex.Lock()
	service.pending = append(service.pending, entry)
	service.mutex.Unlock()
	service.publisher.Publish(domain.EventPromptRequested, prompt)

	timer := time.NewTimer(service.deadline)
	defer timer.Stop()
	select {
	case answer := <-entry.answer:
		if answer.Choice == domain.ChoiceCancel {
			return answer, failures.New(failures.KindCancelled, "Cancelled.")
		}
		return answer, nil
	case <-ctx.Done():
		service.remove(prompt.Identifier)
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}, failures.New(failures.KindCancelled, "Cancelled.")
	case <-timer.C:
		service.remove(prompt.Identifier)
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}, failures.New(failures.KindNoAnswer, "Nobody answered the question in time.")
	}
}

// Pending returns the prompts waiting, oldest first.
func (service *Service) Pending() []domain.PromptRequestedEvent {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	prompts := make([]domain.PromptRequestedEvent, 0, len(service.pending))
	for _, entry := range service.pending {
		prompts = append(prompts, entry.prompt)
	}
	return prompts
}

// Answer gives the user's answer to a prompt.
func (service *Service) Answer(identifier string, answer domain.PromptAnswer) error {
	service.mutex.Lock()
	var found *waiting
	for _, entry := range service.pending {
		if entry.prompt.Identifier == identifier {
			found = entry
			break
		}
	}
	service.mutex.Unlock()
	if found == nil {
		return failures.New(failures.KindNotFound, "This question is no longer waiting.")
	}
	found.answer <- answer
	service.remove(identifier)
	return nil
}

func (service *Service) remove(identifier string) {
	service.mutex.Lock()
	removed := false
	for index, entry := range service.pending {
		if entry.prompt.Identifier == identifier {
			service.pending = append(service.pending[:index], service.pending[index+1:]...)
			removed = true
			break
		}
	}
	service.mutex.Unlock()
	if removed {
		service.publisher.Publish(domain.EventPromptResolved, domain.PromptResolvedEvent{Identifier: identifier})
	}
}
