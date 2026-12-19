package main

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func Test_eventBatcher(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var messagesSent []string
		sent := func() []string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(messagesSent)
		}
		b := newEventBatcher(15*time.Second, func(_ bool, messages ...string) error {
			mu.Lock()
			defer mu.Unlock()
			messagesSent = append(messagesSent, messages...)
			return nil
		})
		key := batchKey{source: "github", repo: "user/repo"}
		b.add(key, githubEvent("create", webhook{Sender: human, Refspec: "v1", RefType: "tag"}))
		time.Sleep(10 * time.Second)
		b.add(key, githubEvent("push", webhook{Sender: human, Pusher: Pusher{Name: "human"}, Refspec: "refs/tags/v1", Created: true}))
		synctest.Wait()
		if len(sent()) != 0 {
			t.Fatalf("sent %v before the delay", sent())
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		want := []string{"[user/repo] human created tag v1"}
		if !slices.Equal(sent(), want) {
			t.Fatalf("sent = %v, want %v", sent(), want)
		}

		b.add(key, githubEvent("create", webhook{Sender: human, Refspec: "v2", RefType: "tag"}))
		b.flushAll()
		want = append(want, "[user/repo] human created tag v2")
		if !slices.Equal(sent(), want) {
			t.Fatalf("sent after flushAll = %v, want %v", sent(), want)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if !slices.Equal(sent(), want) {
			t.Fatalf("flushed events were sent again: %v", sent())
		}
	})
}

func Test_handleWebhook_batches(t *testing.T) {
	client := &mockRecordingIRCPluginClient{}
	announcer := &githubWebhookHandler{sender: client}
	b := newEventBatcher(time.Hour, announcer.sendMessage)
	g := &githubWebhookHandler{sender: client, batcher: b, ignoredSenders: []string{"ignored"}}
	body, err := getTestDataBytes("push/basic.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.handleWebhook("push", body); err != nil {
		t.Fatal(err)
	}
	if err := g.handleWebhook("create", []byte(`{"ref":"x","ref_type":"branch","sender":{"login":"ignored"}}`)); err != nil {
		t.Fatal(err)
	}
	if len(client.messages) != 0 {
		t.Fatalf("sent %v before flushing", client.messages)
	}
	b.flushAll()
	if len(client.messages) != 1 {
		t.Errorf("sent = %v, want one message", client.messages)
	}
}
