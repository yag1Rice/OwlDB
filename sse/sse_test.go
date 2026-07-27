package sse

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"
)

func TestSimpleSubscriptionAndEnqueue(t *testing.T) {
	m := NewPubSubManager()
	path := "db/doc"
	inbox, _ := m.AddSubscriber(path, nil)

	eventName := "update"
	eventData := `data1`
	m.Enqueue(path, eventName, eventData)

	msg, received := receiveWithTimeout(t, inbox, 100*time.Millisecond)
	if !received {
		t.Fatal("Test timed out waiting for event")
	}

	expectedMsg := fmt.Sprintf("event: %s\ndata: %s\n", eventName, eventData)
	if !strings.HasPrefix(msg, expectedMsg) {
		t.Errorf("Expected message prefix %q but got %q", expectedMsg, msg)
	}
}

func TestDocumentIntervalSubscription(t *testing.T) {
	m := NewPubSubManager()
	collectionPath := "db/doc"
	interval := []string{"", string(unicode.MaxRune)}
	inbox, _ := m.AddSubscriber(collectionPath, interval)

	pathWithin := "db/doc"
	m.Enqueue(pathWithin, "update", "data1")
	msg, received := receiveWithTimeout(t, inbox, 100*time.Millisecond)
	if !received {
		t.Fatal("subscriber did not receive an event for a path within its interval")
	}
	if !strings.Contains(msg, "data1") {
		t.Errorf("expected message to contain 'data1' but got %q", msg)
	}

	pathOutside := "db/doc/foo"
	m.Enqueue(pathOutside, "update", "data2")
	_, received = receiveWithTimeout(t, inbox, 50*time.Millisecond)
	if received {
		t.Fatal("subscriber received an event for a path outside its interval")
	}
}

func TestCollectionIntervalSubscription(t *testing.T) {
	m := NewPubSubManager()
	collectionPath := "db/doc/col"
	interval := []string{"and", "car"}
	inbox, _ := m.AddSubscriber(collectionPath, interval)

	pathWithin := "db/doc/col/bat"
	m.Enqueue(pathWithin, "update", "data1")
	msg, received := receiveWithTimeout(t, inbox, 100*time.Millisecond)
	if !received {
		t.Fatal("subscriber did not receive an event for a path within its interval")
	}
	if !strings.Contains(msg, "data1") {
		t.Errorf("expected message to contain 'data1' but got %q", msg)
	}

	pathOutsideGreater := "db/doc/col/dog"
	m.Enqueue(pathOutsideGreater, "update", "data2")
	_, received = receiveWithTimeout(t, inbox, 50*time.Millisecond)
	if received {
		t.Fatal("subscriber received an event for a path outside its interval (greater)")
	}

	pathOutsideLess := "db/doc/col/an"
	m.Enqueue(pathOutsideLess, "update", "data3")
	_, received = receiveWithTimeout(t, inbox, 50*time.Millisecond)
	if received {
		t.Fatal("subscriber received an event for a path outside its interval (less)")
	}

	subCollectionPath := "db/doc/col/bat/bar"
	m.Enqueue(subCollectionPath, "update", "data4")
	_, received = receiveWithTimeout(t, inbox, 50*time.Millisecond)
	if received {
		t.Fatal("subscriber received an event for a sub-collection, which should not match")
	}

	shortCollectionPath := "db/doc"
	m.Enqueue(shortCollectionPath, "update", "data5")
	_, received = receiveWithTimeout(t, inbox, 50*time.Millisecond)
	if received {
		t.Fatal("subscriber received an event for a path which should not match")
	}
}

func TestRemoveSubscriber(t *testing.T) {
	m := NewPubSubManager()
	path := "db/foo"

	inbox, id := m.AddSubscriber(path, nil)

	m.Enqueue(path, "update", "data1")
	_, received := receiveWithTimeout(t, inbox, 50*time.Millisecond)
	if !received {
		t.Fatal("subscriber did not receive initial event before removal")
	}

	m.RemoveSubscriber(id)
	m.RemoveSubscriber(-1) // also try removing a non-existent subscriber

	m.Enqueue(path, "update", "data2")

	msg, ok := <-inbox
	if ok {
		t.Fatalf("subscriber's channel remained open after removal and received a message: %s", msg)
	}
}

func TestMultipleSubscribers(t *testing.T) {
	m := NewPubSubManager()
	path := "db/all"
	numSubscribers := 5

	inboxes := make([]chan string, numSubscribers)
	for i := 0; i < numSubscribers; i++ {
		inboxes[i], _ = m.AddSubscriber(path, nil)
	}

	m.Enqueue(path, "update", "foo")

	var wg sync.WaitGroup
	wg.Add(numSubscribers)

	for i := 0; i < numSubscribers; i++ {
		go func(i int) {
			defer wg.Done()
			_, received := receiveWithTimeout(t, inboxes[i], 100*time.Millisecond)
			if !received {
				t.Errorf("subscriber %d did not receive the broadcast event", i)
			}
		}(i)
	}

	wg.Wait()
}

func TestEventOrderForMultipleSubscribers(t *testing.T) {
	numSubscribers := 50
	numEvents := 500
	path := "db"
	receiveTimeout := 1 * time.Second

	m := NewPubSubManager()
	var consumerWg sync.WaitGroup
	consumerWg.Add(numSubscribers)

	for i := 0; i < numSubscribers; i++ {
		inbox, _ := m.AddSubscriber(path, nil)

		go func(subscriberID int, inbox chan string) {
			defer consumerWg.Done()

			for j := 0; j < numEvents; j++ {
				msg, received := receiveWithTimeout(t, inbox, receiveTimeout)
				if !received {
					t.Errorf("timed out waiting for event %d", j)
					return
				}

				expectedData := fmt.Sprintf("data: event-%d", j)
				if !strings.Contains(msg, expectedData) {
					t.Errorf("received events out of order: expected to contain %q, got %q", expectedData, msg)
				}
			}
		}(i, inbox)
	}

	for i := 0; i < numEvents; i++ {
		m.Enqueue(path, "update", fmt.Sprintf("event-%d", i))
	}

	consumerWg.Wait()
}

func TestMultipleSubscribersConcurrentEvents(t *testing.T) {
	path := "db"
	receiveTimeout := 1 * time.Second

	numSubscribers := 100
	numPublishers := 50
	numEventsPerPublisher := 20

	m := NewPubSubManager()
	var (
		consumerWg    sync.WaitGroup
		producerWg    sync.WaitGroup
		receivedCount atomic.Int64
	)

	consumerWg.Add(numSubscribers)
	for i := 0; i < numSubscribers; i++ {
		inbox, _ := m.AddSubscriber(path, nil)

		go func(subscriberIndex int, inbox chan string) {
			defer consumerWg.Done()

			for j := 0; j < numPublishers*numEventsPerPublisher; j++ {
				_, received := receiveWithTimeout(t, inbox, receiveTimeout)
				if !received {
					t.Errorf("subscriber %d timed out waiting for event #%d", subscriberIndex, j+1)
					return
				}
				receivedCount.Add(1)
			}
		}(i, inbox)
	}

	producerWg.Add(numPublishers)
	for i := 0; i < numPublishers; i++ {
		go func(publisherID int) {
			defer producerWg.Done()
			for j := 0; j < numEventsPerPublisher; j++ {
				m.Enqueue(path, "update", fmt.Sprintf("publisher-%d-event-%d", publisherID, j))
			}
		}(i)
	}

	producerWg.Wait()
	consumerWg.Wait()

	finalCount := receivedCount.Load()
	expectedFinalCount := numSubscribers * numPublishers * numEventsPerPublisher
	if int(finalCount) != expectedFinalCount {
		t.Errorf("expected %d total events but got %d", expectedFinalCount, int(finalCount))
	}
}

func receiveWithTimeout(t *testing.T, c chan string, timeout time.Duration) (string, bool) {
	t.Helper()
	select {
	case msg, ok := <-c:
		if !ok {
			return "", false
		}
		return msg, true
	case <-time.After(timeout):
		return "", false
	}
}
