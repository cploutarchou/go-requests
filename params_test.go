package go_requests

import (
	"reflect"
	"sync"
	"testing"
)

func TestQueryParams_Add(t *testing.T) {
	q := newQueryParams()
	q.Add("tag", "a").Add("tag", "b").Add("page", "1")

	if got, want := q.take(), "page=1&tag=a&tag=b"; got != want {
		t.Errorf("encoded = %q, want %q", got, want)
	}
}

func TestQueryParams_Set(t *testing.T) {
	q := newQueryParams()
	q.Add("tag", "a").Add("tag", "b").Set("tag", "c")

	if got, want := q.take(), "tag=c"; got != want {
		t.Errorf("encoded = %q, want %q", got, want)
	}
}

func TestQueryParams_Get(t *testing.T) {
	q := NewQueryParams().Add("tag", "a").Add("tag", "b")

	if got := q.Get("tag"); got != "a" {
		t.Errorf(`Get("tag") = %q, want "a"`, got)
	}
	if got := q.Get("missing"); got != "" {
		t.Errorf(`Get("missing") = %q, want ""`, got)
	}
}

func TestQueryParams_Clone(t *testing.T) {
	original := NewQueryParams().Set("tags", "dogs").Set("empty", "").Add("id", "1").Add("id", "2")
	clone := original.Clone()

	if want := map[string]string{"tags": "dogs", "empty": "", "id": "1"}; !reflect.DeepEqual(clone.Values(), want) {
		t.Errorf("clone = %v, want %v", clone.Values(), want)
	}
	clone.Set("tags", "cats").Add("id", "3")
	if got := original.Get("tags"); got != "dogs" {
		t.Errorf("changing the clone changed the original: %q", got)
	}
	if got, want := original.(*queryParams).take(), "empty=&id=1&id=2&tags=dogs"; got != want {
		t.Errorf("original = %q, want %q", got, want)
	}
}

func TestQueryParams_ResetAndDel(t *testing.T) {
	q := NewQueryParams().Set("a", "1").Set("b", "2")

	if q.Del("a"); q.Len() != 1 {
		t.Errorf("Len() after Del = %d, want 1", q.Len())
	}
	if q.Reset(); q.Len() != 0 {
		t.Errorf("Len() after Reset = %d, want 0", q.Len())
	}
	if q.Set("c", "3"); q.Get("c") != "3" {
		t.Error("Set does not work after Reset")
	}
}

func TestQueryParams_ConcurrentUse(t *testing.T) {
	q := newQueryParams()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.Set("k", "v").Add("k", "w")
			_ = q.Values()
			_ = q.Clone()
			_ = q.take()
		}()
	}
	wg.Wait()
}
