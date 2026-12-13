package main

import (
	"context"
	"testing"
	"time"
)

func TestBriefingItemsOrderAndClear(t *testing.T) {
	items := briefingItems(briefingCounts{Late: 2, CheckedIn: 1, OverdueTasks: 3, Scheduled: 4})
	want := []string{"late", "overdueTasks", "checkedIn", "scheduled"}
	if len(items) != len(want) {
		t.Fatalf("got %d items", len(items))
	}
	for i, key := range want {
		if items[i].Key != key {
			t.Fatalf("item %d = %s, want %s", i, items[i].Key, key)
		}
	}
	if items[0].Priority != "high" || items[2].Priority != "medium" {
		t.Fatal("priorities wrong")
	}
	if clear := briefingItems(briefingCounts{}); len(clear) != 1 || clear[0].Key != "clear" {
		t.Fatal("empty day should report clear")
	}
}

func TestBriefingCountsClamped(t *testing.T) {
	c := briefingCounts{Late: -5, Total: 1 << 30, Language: "fr"}
	c.clamp()
	if c.Late != 0 || c.Total != 100000 || c.Language != "en" {
		t.Fatalf("clamp failed: %+v", c)
	}
}

func TestBriefingNarrativeIsCached(t *testing.T) {
	c := briefingCounts{Language: "en", Total: 777}
	briefingCache.Lock()
	briefingCache.entries[c] = cachedNarrative{"cached sentence", "m", time.Now()}
	briefingCache.Unlock()
	text, model, ok := cachedBriefingNarrative(context.Background(), c, time.Now())
	if !ok || text != "cached sentence" || model != "m" {
		t.Fatalf("expected cache hit, got %q %q %v", text, model, ok)
	}
}
