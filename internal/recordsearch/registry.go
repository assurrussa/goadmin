// Package recordsearch dispatches explicitly registered, permission-scoped record searches.
package recordsearch

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/assurrussa/goadmin/internal/auth"
)

const (
	maxActive            = 4
	maxActivePerProvider = 2
	searchTimeout        = 2 * time.Second
	MaxItemsPerProvider  = 5
	maxItemsPerSearch    = 20
)

type Actor struct {
	AdminID   int64
	SubjectID string
}

type Provider struct {
	Key           string
	Title         Text
	PermissionKey auth.PermissionKey
	Search        func(context.Context, Actor, string, int) ([]Item, error)
}

// Registry holds an immutable list of providers and the shared admission counters
// for one runtime. Provider callbacks are borrowed from the host.
type Registry struct {
	providers []Provider

	mu          sync.Mutex
	active      int
	perProvider []int
	changed     chan struct{}
	closed      bool
	requests    map[*work]context.CancelFunc
}

// work belongs to one HTTP request. Its completed results may be published by
// provider goroutines, under Registry.mu, until the handler seals the response.
type work struct {
	completed []outcome
	count     int
	sealed    bool
}

type outcome struct {
	items []Item
	ok    bool
}

// New rejects invalid and duplicate provider registrations before requests are served.
func New(providers []Provider) (*Registry, error) {
	seen := make(map[string]bool, len(providers))
	for _, provider := range providers {
		if seen[provider.Key] {
			return nil, fmt.Errorf("duplicate record search provider %q", provider.Key)
		}
		if err := validateProvider(provider); err != nil {
			return nil, err
		}
		seen[provider.Key] = true
	}
	return &Registry{
		providers:   slices.Clone(providers),
		perProvider: make([]int, len(providers)),
		changed:     make(chan struct{}),
		requests:    make(map[*work]context.CancelFunc),
	}, nil
}

var stableKey = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)

func validateProvider(provider Provider) error {
	if !stableKey.MatchString(provider.Key) || strings.HasPrefix(provider.Key, "goadmin.") {
		return fmt.Errorf("invalid record search provider key %q", provider.Key)
	}
	if !validTitle(provider.Title.Text) || !optionalTitle(provider.Title.RU) || !optionalTitle(provider.Title.EN) {
		return fmt.Errorf("record search provider %q has an invalid title", provider.Key)
	}
	key := provider.PermissionKey
	if key.IsZero() || auth.ParsePermissionKey(key.String()) != key {
		return fmt.Errorf("record search provider %q requires a valid permission", provider.Key)
	}
	if provider.Search == nil {
		return fmt.Errorf("record search provider %q requires a callback", provider.Key)
	}
	return nil
}

func (r *Registry) HasProviders() bool {
	return r != nil && len(r.providers) != 0
}

// Search resolves provider permissions on the request goroutine and runs admitted
// callbacks under a shared deadline. Authorization errors do not disclose the
// affected provider's descriptor.
func (r *Registry) Search(
	parent context.Context,
	actor Actor,
	query string,
	authorize func(context.Context, auth.PermissionKey) (bool, error),
) Response {
	if !r.HasProviders() || actor.AdminID <= 0 || actor.SubjectID == "" {
		return Response{Groups: []Group{}}
	}
	if authorize == nil {
		return Response{Groups: []Group{}, Partial: true}
	}

	ctx, cancel := context.WithTimeout(parent, searchTimeout)
	defer cancel()
	actor.SubjectID = strings.Clone(actor.SubjectID)
	query = strings.Clone(query)
	current := &work{completed: make([]outcome, len(r.providers))}
	if !r.register(current, cancel) {
		return Response{Groups: []Group{}, Partial: true}
	}

	visible, pending, partial := r.authorize(ctx, current, actor, query, authorize)
	for {
		remaining, changed, done := r.admit(ctx, current, actor, query, pending, len(visible))
		if done {
			break
		}
		pending = remaining
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}

	r.mu.Lock()
	delete(r.requests, current)
	current.sealed = true
	r.mu.Unlock()
	return r.response(current, visible, partial)
}

func (r *Registry) register(current *work, cancel context.CancelFunc) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	r.requests[current] = cancel
	return true
}

func (r *Registry) authorize(
	ctx context.Context,
	current *work,
	actor Actor,
	query string,
	authorize func(context.Context, auth.PermissionKey) (bool, error),
) (visible, pending []int, partial bool) {
	// Permission predicates run on the request goroutine. Repeated keys share the
	// same decision within this search and are re-authorized on the next request.
	type decision struct {
		allowed bool
		err     error
	}
	decisions := make(map[auth.PermissionKey]decision)
	for index, provider := range r.providers {
		if !withinBudget(ctx) {
			return visible, pending, true
		}
		verdict, checked := decisions[provider.PermissionKey]
		if !checked {
			verdict.allowed, verdict.err = authorize(ctx, provider.PermissionKey)
			decisions[provider.PermissionKey] = verdict
		}
		if !withinBudget(ctx) {
			return visible, pending, true
		}
		if verdict.err != nil {
			partial = true
			continue
		}
		if !verdict.allowed {
			continue
		}
		visible = append(visible, index)
		pending = append(pending, index)
		pending, _, _ = r.admit(ctx, current, actor, query, pending, len(visible))
	}
	return visible, pending, partial
}

// admit obtains both slots under the same lock. It never takes a global slot for
// a saturated provider. The change channel is read under the same lock as the
// counters so a release between checking and waiting is visible to the caller.
func (r *Registry) admit(
	ctx context.Context,
	current *work,
	actor Actor,
	query string,
	pending []int,
	expected int,
) (remaining []int, changed <-chan struct{}, done bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !withinBudget(ctx) || current.count == expected {
		return pending, nil, true
	}
	remaining = pending[:0]
	for _, index := range pending {
		if r.active >= maxActive || r.perProvider[index] >= maxActivePerProvider || !withinBudget(ctx) {
			remaining = append(remaining, index)
			continue
		}
		r.active++
		r.perProvider[index]++
		go r.runProvider(ctx, current, index, actor, query)
	}
	return remaining, r.changed, false
}

func (r *Registry) runProvider(ctx context.Context, current *work, index int, actor Actor, query string) {
	result := outcome{}
	defer func() { r.finish(ctx, current, index, result) }()

	r.mu.Lock()
	admitted := !r.closed && withinBudget(ctx)
	r.mu.Unlock()
	if admitted {
		result = invoke(ctx, r.providers[index].Search, actor, query)
	}
}

func invoke(
	ctx context.Context,
	search func(context.Context, Actor, string, int) ([]Item, error),
	actor Actor,
	query string,
) (result outcome) {
	defer func() {
		if recover() != nil {
			// Host errors and panic payloads may contain search text or private data.
			result = outcome{}
		}
	}()
	items, err := search(ctx, actor, query, MaxItemsPerProvider)
	if err != nil || !withinBudget(ctx) || !validItems(items) {
		return outcome{}
	}
	return outcome{items: slices.Clone(items), ok: true}
}

func (r *Registry) finish(ctx context.Context, current *work, index int, result outcome) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed && !current.sealed && withinBudget(ctx) {
		current.completed[index] = result
		current.count++
	}
	r.active--
	r.perProvider[index]--
	if !r.closed {
		close(r.changed)
		r.changed = make(chan struct{})
	}
}

func withinBudget(ctx context.Context) bool {
	deadline, set := ctx.Deadline()
	return ctx.Err() == nil && (!set || time.Now().Before(deadline))
}

// Close rejects new admissions and cancels current searches. Callbacks retain
// their slots until they actually return, even if they ignore cancellation.
func (r *Registry) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	close(r.changed)
	requests := r.requests
	r.requests = nil
	r.mu.Unlock()

	for _, cancel := range requests {
		cancel()
	}
}
