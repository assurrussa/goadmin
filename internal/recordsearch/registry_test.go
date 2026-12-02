package recordsearch //nolint:testpackage // Exercises admission counters and the reserve-before-start cancellation edge.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/goccy/go-json"
	"github.com/stretchr/testify/require"

	"github.com/assurrussa/goadmin/internal/auth"
)

var testActor = Actor{AdminID: 1, SubjectID: "admin-subject"}

func provider(key string, search func(context.Context, Actor, string, int) ([]Item, error)) Provider {
	return Provider{
		Key:           key,
		Title:         Text{Text: key},
		PermissionKey: auth.NewPermissionKey(auth.PermissionDomain(key), auth.PermissionActionRead),
		Search:        search,
	}
}

func allowAll(context.Context, auth.PermissionKey) (bool, error) {
	return true, nil
}

func createRegistry(t *testing.T, registered ...Provider) *Registry {
	t.Helper()
	registry, err := New(registered)
	require.NoError(t, err)
	t.Cleanup(registry.Close)
	return registry
}

func searchInBackground(
	ctx context.Context,
	registry *Registry,
	authorize func(context.Context, auth.PermissionKey) (bool, error),
) <-chan Response {
	result := make(chan Response, 1)
	go func() { result <- registry.Search(ctx, testActor, "term", authorize) }()
	return result
}

func recv[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case received := <-ch:
		return received
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for synchronized search test")
		var zero T
		return zero
	}
}

func awaitActive(t *testing.T, registry *Registry, count int) {
	t.Helper()
	timeout := time.NewTimer(time.Second)
	defer timeout.Stop()
	for {
		registry.mu.Lock()
		active := registry.active
		changed := registry.changed
		closed := registry.closed
		registry.mu.Unlock()
		if active == count {
			return
		}
		if closed {
			t.Fatalf("registry closed with %d active calls, want %d", active, count)
		}
		select {
		case <-changed:
		case <-timeout.C:
			t.Fatalf("last observed active calls %d, want %d", active, count)
		}
	}
}

func TestSaturatedProviderLeavesAdmissionForAnother(t *testing.T) {
	t.Parallel()
	startedA := make(chan struct{}, 3)
	unblockA := make(chan struct{})
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(unblockA) }) })
	startedB := make(chan struct{})
	registry := createRegistry(t,
		provider("a", func(context.Context, Actor, string, int) ([]Item, error) {
			startedA <- struct{}{}
			<-unblockA
			return nil, nil
		}),
		provider("b", func(context.Context, Actor, string, int) ([]Item, error) {
			close(startedB)
			return []Item{{Key: "1", Title: "B record", Href: "/b/1"}}, nil
		}),
	)

	onlyA := func(_ context.Context, key auth.PermissionKey) (bool, error) {
		return key.Domain == "a", nil
	}
	activeCtx, cancelActive := context.WithCancel(t.Context())
	defer cancelActive()
	active1 := searchInBackground(activeCtx, registry, onlyA)
	active2 := searchInBackground(activeCtx, registry, onlyA)
	recv(t, startedA)
	recv(t, startedA)

	waitCtx, cancelWaiting := context.WithCancel(t.Context())
	defer cancelWaiting()
	waiting := searchInBackground(waitCtx, registry, allowAll)
	recv(t, startedB)
	// B published its result without taking A's slot.
	awaitActive(t, registry, 2)
	cancelWaiting()
	response := recv(t, waiting)
	require.True(t, response.Partial)
	require.Len(t, response.Groups, 2)
	require.Equal(t, "unavailable", response.Groups[0].Status)
	require.Equal(t, "ok", response.Groups[1].Status)
	require.Len(t, response.Groups[1].Items, 1)

	cancelActive()
	require.True(t, recv(t, active1).Partial)
	require.True(t, recv(t, active2).Partial)
	// The callbacks ignore cancellation and still own their slots.
	awaitActive(t, registry, 2)
	release.Do(func() { close(unblockA) })
	awaitActive(t, registry, 0)
	require.Empty(t, startedA, "a cancelled waiter must not start after a slot is released")
}

func TestRuntimeAdmissionNeverExceedsFour(t *testing.T) {
	t.Parallel()
	started := make(chan string, 6)
	unblock := make(chan struct{})
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(unblock) }) })
	var current atomic.Int64
	var peak atomic.Int64
	registry := createRegistry(t, sixBlockingProviders(started, unblock, &current, &peak)...)
	results := searchInBackground(t.Context(), registry, allowAll)
	initial := make([]string, 0, maxActive)
	for range maxActive {
		initial = append(initial, recv(t, started))
	}
	require.ElementsMatch(t, []string{"p0", "p1", "p2", "p3"}, initial)
	require.EqualValues(t, maxActive, peak.Load())
	require.Empty(t, started)
	release.Do(func() { close(unblock) })
	require.ElementsMatch(t, []string{"p4", "p5"}, []string{recv(t, started), recv(t, started)})
	response := recv(t, results)
	require.Len(t, response.Groups, 6)
	require.False(t, response.Partial)
	require.EqualValues(t, maxActive, peak.Load())
}

func sixBlockingProviders(
	started chan<- string,
	unblock <-chan struct{},
	current, peak *atomic.Int64,
) []Provider {
	providers := make([]Provider, 0, 6)
	for index := range 6 {
		key := fmt.Sprintf("p%d", index)
		providers = append(providers, provider(key, func(context.Context, Actor, string, int) ([]Item, error) {
			now := current.Add(1)
			defer current.Add(-1)
			for previous := peak.Load(); now > previous; previous = peak.Load() {
				if peak.CompareAndSwap(previous, now) {
					break
				}
			}
			started <- key
			<-unblock
			return nil, nil
		}))
	}
	return providers
}

func TestDeadlineKeepsTimelyResultsAndRejectsLateDelivery(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		unblock := make(chan struct{})
		registry := createRegistry(t,
			provider("slow", func(context.Context, Actor, string, int) ([]Item, error) {
				<-unblock
				return []Item{{Key: "late", Title: "Late record", Href: "/slow/late"}}, nil
			}),
			provider("fast", func(context.Context, Actor, string, int) ([]Item, error) {
				return []Item{{Key: "now", Title: "Timely record", Href: "/fast/now"}}, nil
			}),
		)
		start := time.Now()
		pending := searchInBackground(t.Context(), registry, allowAll)
		response := <-pending
		require.Equal(t, searchTimeout, time.Since(start))
		require.True(t, response.Partial)
		require.Empty(t, response.Groups[0].Items)
		require.Len(t, response.Groups[1].Items, 1)

		awaitActive(t, registry, 1)
		close(unblock)
		synctest.Wait()
		awaitActive(t, registry, 0)
		require.Empty(t, response.Groups[0].Items)
	})
}

func TestCancellationBetweenReservationAndStart(t *testing.T) {
	t.Parallel()
	var called atomic.Bool
	registry := createRegistry(t, provider("a", func(context.Context, Actor, string, int) ([]Item, error) {
		called.Store(true)
		return nil, nil
	}))
	ctx, cancel := context.WithCancel(t.Context())
	// Model the state handed to a worker that has been reserved but not yet scheduled.
	registry.mu.Lock()
	registry.active++
	registry.perProvider[0]++
	registry.mu.Unlock()
	cancel()
	registry.runProvider(ctx, &work{completed: make([]outcome, 1)}, 0, testActor, "term")
	require.False(t, called.Load())
	require.Zero(t, registry.active)
	require.Zero(t, registry.perProvider[0])
}

func TestShutdownCancelsRunningSearchAndRejectsFurtherWork(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	cancelled := make(chan struct{})
	registry := createRegistry(t, provider("a", func(ctx context.Context, _ Actor, _ string, _ int) ([]Item, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	}))
	pending := searchInBackground(t.Context(), registry, allowAll)
	recv(t, started)
	registry.Close()
	recv(t, cancelled)
	require.True(t, recv(t, pending).Partial)
	response := registry.Search(t.Context(), testActor, "term", allowAll)
	require.True(t, response.Partial)
	require.Empty(t, response.Groups)
}

func TestProviderFailuresAndAuthorizationDoNotLeak(t *testing.T) {
	t.Parallel()
	var hiddenCalls atomic.Int64
	ok := provider("visible", func(_ context.Context, actor Actor, query string, limit int) ([]Item, error) {
		return []Item{{
			Key:   strconv.FormatInt(actor.AdminID, 10),
			Title: fmt.Sprintf("%s %s, max %d", actor.SubjectID, query, limit),
			Href:  "/visible",
		}}, nil
	})
	fail := provider("error", func(context.Context, Actor, string, int) ([]Item, error) {
		return nil, errors.New("hidden error payload")
	})
	panics := provider("panic", func(context.Context, Actor, string, int) ([]Item, error) {
		panic("hidden panic payload")
	})
	hidden := func(context.Context, Actor, string, int) ([]Item, error) {
		hiddenCalls.Add(1)
		return nil, nil
	}
	registry := createRegistry(t, ok, provider("unknown-policy", hidden), provider("denied", hidden), fail, panics)
	authorize := func(_ context.Context, key auth.PermissionKey) (bool, error) {
		switch key.Domain {
		case "unknown-policy":
			return false, errors.New("hidden authorization failure")
		case "denied":
			return false, nil
		default:
			return true, nil
		}
	}

	for range 3 {
		response := registry.Search(t.Context(), testActor, "term", authorize)
		require.True(t, response.Partial)
		require.Len(t, response.Groups, 3)
		require.Equal(t, Group{
			ProviderKey: "visible",
			Title:       Text{Text: "visible"},
			Status:      "ok",
			Items:       []Item{{Key: "1", Title: "admin-subject term, max 5", Href: "/visible"}},
		}, response.Groups[0])
		require.Equal(t, "unavailable", response.Groups[1].Status)
		require.Equal(t, "unavailable", response.Groups[2].Status)
		encoded, err := json.Marshal(response)
		require.NoError(t, err)
		checkNoSecrets(t, encoded)
	}
	require.Zero(t, hiddenCalls.Load())
	awaitActive(t, registry, 0)
}

func checkNoSecrets(t *testing.T, payload []byte) {
	t.Helper()
	for _, value := range []string{"unknown-policy", "denied", "hidden", "permissionKey"} {
		require.NotContains(t, string(payload), value)
	}
}

func TestOnlyDeniedAndFailedAuthorizations(t *testing.T) {
	t.Parallel()
	var called atomic.Bool
	search := func(context.Context, Actor, string, int) ([]Item, error) {
		called.Store(true)
		return nil, nil
	}
	registry := createRegistry(t, provider("a", search), provider("b", search))
	res := registry.Search(t.Context(), testActor, "term", func(_ context.Context, key auth.PermissionKey) (bool, error) {
		if key.Domain == "a" {
			return false, nil
		}
		return true, errors.New("unverified permission")
	})
	require.Empty(t, res.Groups)
	require.True(t, res.Partial)
	require.False(t, called.Load())
}

func TestValidationPreservesHealthyGroups(t *testing.T) {
	t.Parallel()
	for _, href := range []string{"//elsewhere.example", "/%2Felsewhere.example", "/%252Felsewhere.example", "/../private"} {
		t.Run(href, func(t *testing.T) {
			t.Parallel()
			bad := provider("bad", func(context.Context, Actor, string, int) ([]Item, error) {
				return []Item{{Key: "1", Title: "Bad", Href: href}}, nil
			})
			good := provider("good", func(context.Context, Actor, string, int) ([]Item, error) {
				return []Item{{Key: "1", Title: "Good", Href: "/products/1"}}, nil
			})
			registry := createRegistry(t, bad, good)
			response := registry.Search(t.Context(), testActor, "term", allowAll)
			require.True(t, response.Partial)
			require.Equal(t, "unavailable", response.Groups[0].Status)
			require.Empty(t, response.Groups[0].Items)
			require.Equal(t, "ok", response.Groups[1].Status)
		})
	}
}

func TestResponseItemAndByteLimits(t *testing.T) {
	t.Parallel()
	registered := make([]Provider, 0, 7)
	for index := range 7 {
		key := fmt.Sprintf("p%d", index)
		registered = append(registered, provider(key, func(context.Context, Actor, string, int) ([]Item, error) {
			items := make([]Item, 0, MaxItemsPerProvider)
			for itemIndex := range MaxItemsPerProvider {
				items = append(items, Item{
					Key: strconv.Itoa(itemIndex), Title: "Same title", Href: fmt.Sprintf("/%s/%d", key, itemIndex),
				})
			}
			return items, nil
		}))
	}
	registry := createRegistry(t, registered...)
	response := registry.Search(t.Context(), testActor, "term", allowAll)
	require.False(t, response.Partial)
	require.Len(t, response.Groups, 7)
	for index, group := range response.Groups {
		require.Equal(t, registered[index].Key, group.ProviderKey)
		expected := 3
		if index == 6 {
			expected = 2
		}
		require.Len(t, group.Items, expected)
	}

	groups := make([]Group, 0, 30)
	for range 30 {
		groups = append(groups, Group{
			ProviderKey: "large", Status: "ok", Title: Text{Text: strings.Repeat("<", maxTitleBytes)},
		})
	}
	bounded := boundResponse(groups, false)
	encoded, err := json.Marshal(bounded)
	require.NoError(t, err)
	require.LessOrEqual(t, len(encoded), maxResponseSize)
	require.True(t, bounded.Partial)
	require.NotEmpty(t, bounded.Groups)
}

func TestRegistryRejectsBadDescriptors(t *testing.T) {
	t.Parallel()
	valid := provider("valid", func(context.Context, Actor, string, int) ([]Item, error) { return nil, nil })
	duplicate, err := New([]Provider{valid, valid})
	require.ErrorContains(t, err, "duplicate")
	require.Nil(t, duplicate)

	bad := valid
	bad.PermissionKey = auth.PermissionKey{}
	registry, err := New([]Provider{bad})
	require.ErrorContains(t, err, "valid permission")
	require.Nil(t, registry)
}
