package prompts

import (
	"context"
	"sync"
	"testing"
	"time"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
)

const waitLimit = 5 * time.Second

type recorder struct {
	mutex    sync.Mutex
	events   []eventbus.Event
	requests chan domain.PromptRequestedEvent
}

func newRecorder() *recorder {
	return &recorder{requests: make(chan domain.PromptRequestedEvent, 10)}
}

func (recorder *recorder) Publish(name string, payload any) {
	recorder.mutex.Lock()
	recorder.events = append(recorder.events, eventbus.Event{Name: name, Payload: payload})
	recorder.mutex.Unlock()
	if prompt, ok := payload.(domain.PromptRequestedEvent); ok && name == domain.EventPromptRequested {
		recorder.requests <- prompt
	}
}

func (recorder *recorder) resolved() []string {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	identifiers := []string{}
	for _, event := range recorder.events {
		if event.Name == domain.EventPromptResolved {
			identifiers = append(identifiers, event.Payload.(domain.PromptResolvedEvent).Identifier)
		}
	}
	return identifiers
}

func (recorder *recorder) nextRequest(t *testing.T) domain.PromptRequestedEvent {
	t.Helper()
	select {
	case prompt := <-recorder.requests:
		return prompt
	case <-time.After(waitLimit):
		t.Fatal("no prompt was published")
		return domain.PromptRequestedEvent{}
	}
}

type outcome struct {
	answer domain.PromptAnswer
	err    error
}

func askInBackground(ctx context.Context, service *Service, prompt domain.PromptRequestedEvent) chan outcome {
	result := make(chan outcome, 1)
	go func() {
		answer, err := service.Ask(ctx, prompt)
		result <- outcome{answer: answer, err: err}
	}()
	return result
}

func waitFor(t *testing.T, result chan outcome) outcome {
	t.Helper()
	select {
	case value := <-result:
		return value
	case <-time.After(waitLimit):
		t.Fatal("Ask did not return")
		return outcome{}
	}
}

func TestAskWaitsForTheAnswer(t *testing.T) {
	publisher := newRecorder()
	service := NewService(publisher)
	result := askInBackground(context.Background(), service, domain.PromptRequestedEvent{Kind: "variable", Title: "Token"})
	prompt := publisher.nextRequest(t)
	if prompt.Identifier == "" || prompt.Details == nil || prompt.Questions == nil || prompt.Choices == nil {
		t.Fatalf("the prompt was not filled in: %+v", prompt)
	}
	pending := service.Pending()
	if len(pending) != 1 || pending[0].Identifier != prompt.Identifier {
		t.Fatalf("pending is %+v", pending)
	}
	select {
	case <-result:
		t.Fatal("Ask returned before the answer")
	case <-time.After(50 * time.Millisecond):
	}
	answer := domain.PromptAnswer{Choice: domain.ChoiceAnswer, Values: map[string]string{"token": "abc"}}
	if err := service.Answer(prompt.Identifier, answer); err != nil {
		t.Fatal(err)
	}
	value := waitFor(t, result)
	if value.err != nil || value.answer.Choice != domain.ChoiceAnswer || value.answer.Values["token"] != "abc" {
		t.Fatalf("Ask returned %+v", value)
	}
	if len(service.Pending()) != 0 {
		t.Fatal("the answered prompt is still pending")
	}
	if resolved := publisher.resolved(); len(resolved) != 1 || resolved[0] != prompt.Identifier {
		t.Fatalf("resolved events %v", resolved)
	}
}

func TestPendingKeepsTheOrder(t *testing.T) {
	publisher := newRecorder()
	service := NewService(publisher)
	first := askInBackground(context.Background(), service, domain.PromptRequestedEvent{Identifier: "first"})
	publisher.nextRequest(t)
	second := askInBackground(context.Background(), service, domain.PromptRequestedEvent{Identifier: "second"})
	publisher.nextRequest(t)
	pending := service.Pending()
	if len(pending) != 2 || pending[0].Identifier != "first" || pending[1].Identifier != "second" {
		t.Fatalf("pending is %+v", pending)
	}
	if err := service.Answer("second", domain.PromptAnswer{Choice: domain.ChoiceOnce}); err != nil {
		t.Fatal(err)
	}
	if value := waitFor(t, second); value.err != nil || value.answer.Choice != domain.ChoiceOnce {
		t.Fatalf("second returned %+v", value)
	}
	if err := service.Answer("first", domain.PromptAnswer{Choice: domain.ChoiceCancel}); err != nil {
		t.Fatal(err)
	}
	if value := waitFor(t, first); !failures.Is(value.err, failures.KindCancelled) {
		t.Fatalf("a cancel answer fails the send, got %v", value.err)
	}
}

func TestCancelWithTheSend(t *testing.T) {
	publisher := newRecorder()
	service := NewService(publisher)
	ctx, cancel := context.WithCancel(context.Background())
	result := askInBackground(ctx, service, domain.PromptRequestedEvent{Identifier: "certificate"})
	publisher.nextRequest(t)
	cancel()
	value := waitFor(t, result)
	if !failures.Is(value.err, failures.KindCancelled) || value.answer.Choice != domain.ChoiceCancel {
		t.Fatalf("Ask returned %+v", value)
	}
	if len(service.Pending()) != 0 {
		t.Fatal("the cancelled prompt is still pending")
	}
	if resolved := publisher.resolved(); len(resolved) != 1 || resolved[0] != "certificate" {
		t.Fatalf("resolved events %v", resolved)
	}
	if err := service.Answer("certificate", domain.PromptAnswer{Choice: domain.ChoiceOnce}); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("answering a cancelled prompt gives %v", err)
	}
}

func TestDeadline(t *testing.T) {
	publisher := newRecorder()
	service := NewService(publisher)
	if service.deadline != answerDeadline {
		t.Fatalf("the deadline is %v", service.deadline)
	}
	service.deadline = 20 * time.Millisecond
	value := waitFor(t, askInBackground(context.Background(), service, domain.PromptRequestedEvent{Identifier: "late"}))
	if !failures.Is(value.err, failures.KindNoAnswer) || value.answer.Choice != domain.ChoiceCancel {
		t.Fatalf("Ask returned %+v", value)
	}
	if len(service.Pending()) != 0 {
		t.Fatal("the expired prompt is still pending")
	}
	if resolved := publisher.resolved(); len(resolved) != 1 || resolved[0] != "late" {
		t.Fatalf("resolved events %v", resolved)
	}
}

func TestAnswerUnknownPrompt(t *testing.T) {
	service := NewService(newRecorder())
	err := service.Answer("missing", domain.PromptAnswer{Choice: domain.ChoiceOnce})
	if !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}
