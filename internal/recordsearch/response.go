package recordsearch

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/goccy/go-json"

	"github.com/assurrussa/goadmin/internal/dashboard"
)

const (
	maxItemKeyBytes = 128
	maxTitleBytes   = 1024
	maxHrefBytes    = 2048
	maxResponseSize = 128 * 1024
)

type Text = dashboard.Text

type Item struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Href  string `json:"href"`
}

type Group struct {
	ProviderKey string `json:"providerKey"`
	Title       Text   `json:"title"`
	Status      string `json:"status"`
	Items       []Item `json:"items"`
}

type Response struct {
	Groups  []Group `json:"groups"`
	Partial bool    `json:"partial"`
}

func (r *Registry) response(current *work, visible []int, partial bool) Response {
	groups := make([]Group, 0, len(visible))
	for _, index := range visible {
		provider := r.providers[index]
		group := Group{ProviderKey: provider.Key, Title: provider.Title, Status: "unavailable", Items: []Item{}}
		if result := current.completed[index]; result.ok {
			group.Status = "ok"
			group.Items = append(group.Items, result.items...)
		} else {
			partial = true
		}
		groups = append(groups, group)
	}
	limitItems(groups)
	return boundResponse(groups, partial)
}

// Allocate one item per group per round, retaining registration order and the
// provider's own ordering, independent of callback completion order.
func limitItems(groups []Group) {
	limits := make([]int, len(groups))
	left := maxItemsPerSearch
	for row := 0; row < MaxItemsPerProvider && left > 0; row++ {
		for index, group := range groups {
			if row < len(group.Items) {
				limits[index]++
				left--
				if left == 0 {
					break
				}
			}
		}
	}
	for index := range groups {
		groups[index].Items = groups[index].Items[:limits[index]]
	}
}

func boundResponse(groups []Group, partial bool) Response {
	response := Response{Groups: groups[:0], Partial: partial}
	used := len(`{"groups":[],"partial":false}`)
	for _, group := range groups {
		encoded, err := json.Marshal(group)
		// Include one separator per group. This conservatively covers both the
		// first group and a change to the shorter "true" partial flag.
		if err != nil || len(encoded)+1 > maxResponseSize-used {
			response.Partial = true
			continue
		}
		used += len(encoded) + 1
		response.Groups = append(response.Groups, group)
	}
	return response
}

func validItems(items []Item) bool {
	if len(items) > MaxItemsPerProvider {
		return false
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !validText(item.Key, maxItemKeyBytes) || seen[item.Key] || !validTitle(item.Title) || !safeHref(item.Href) {
			return false
		}
		seen[item.Key] = true
	}
	return true
}

func validTitle(value string) bool {
	return validText(value, maxTitleBytes)
}

func optionalTitle(value string) bool {
	return value == "" || validTitle(value)
}

func validText(value string, maxBytes int) bool {
	return len(value) <= maxBytes && utf8.ValidString(value) &&
		strings.TrimSpace(value) != "" && !strings.ContainsFunc(value, unicode.IsControl)
}

func safeHref(href string) bool {
	if len(href) > maxHrefBytes || !utf8.ValidString(href) || !dashboard.SafeHref(href) {
		return false
	}
	parsed, err := url.Parse(href)
	if err != nil || !utf8.ValidString(parsed.Path) {
		return false
	}
	// Keep path boundaries unambiguous across intermediaries, including an
	// intermediary that decodes an already-decoded path.
	escaped := strings.ToLower(parsed.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%25") {
		return false
	}
	for segment := range strings.SplitSeq(parsed.Path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}
