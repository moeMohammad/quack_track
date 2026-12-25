package catalog

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// maxSearchVariants caps how many TMDB queries a single search fans out to.
const maxSearchVariants = 4

// searchPageSize caps how many variant-sourced results join the first page.
const searchPageSize = 20

// minVariantSimilarity drops variant-sourced results that barely resemble
// what the user typed; results from the literal query are always kept.
const minVariantSimilarity = 0.3

// popularityWeight blends TMDB popularity into the ranking so that between
// equally good title matches the better-known one wins.
const popularityWeight = 0.15

var abbreviationExpansions = map[string]string{
	"dr":   "doctor",
	"mr":   "mister",
	"mrs":  "missus",
	"st":   "saint",
	"mt":   "mount",
	"vs":   "versus",
	"jr":   "junior",
	"sr":   "senior",
	"capt": "captain",
	"sgt":  "sergeant",
	"lt":   "lieutenant",
	"prof": "professor",
	"det":  "detective",
}

var abbreviationContractions = invertTokenMap(abbreviationExpansions)

func (s *Service) searchPage(ctx context.Context, query string, page int) (tmdbPage[tmdbSearchItem], error) {
	cacheKey := "search:" + strings.ToLower(strings.TrimSpace(query)) + ":" + strconv.Itoa(page)
	return decodeJSON[tmdbPage[tmdbSearchItem]](s.pageCache.GetOrLoad(ctx, cacheKey, searchPageCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.SearchMulti(loadCtx, query, page)
	}))
}

// fetchSearchPages fetches the requested page for the primary query and, on
// the first page only, page one of every generated variant concurrently.
// Variant failures are ignored; only the primary query's error propagates.
func (s *Service) fetchSearchPages(ctx context.Context, variants []string, page int) (tmdbPage[tmdbSearchItem], [][]tmdbSearchItem, error) {
	if page > 1 || len(variants) == 1 {
		primary, err := s.searchPage(ctx, variants[0], page)
		return primary, nil, err
	}
	pages := make([]tmdbPage[tmdbSearchItem], len(variants))
	errs := make([]error, len(variants))
	var wg sync.WaitGroup
	for i, variant := range variants {
		wg.Go(func() {
			pages[i], errs[i] = s.searchPage(ctx, variant, 1)
		})
	}
	wg.Wait()
	if errs[0] != nil {
		return tmdbPage[tmdbSearchItem]{}, nil, errs[0]
	}
	extra := make([][]tmdbSearchItem, 0, len(variants)-1)
	for i := 1; i < len(variants); i++ {
		if errs[i] == nil {
			extra = append(extra, pages[i].Results)
		}
	}
	return pages[0], extra, nil
}

// searchQueryVariants returns the queries to send to TMDB, starting with the
// user's literal query followed by rule-based rewrites: abbreviation
// expansions/contractions and the space-collapsed form.
func searchQueryVariants(query string) []string {
	primary := strings.Join(strings.Fields(query), " ")
	variants := []string{primary}
	normalized := normalizeSearchQuery(primary)
	if normalized == "" {
		return variants
	}
	tokens := strings.Fields(normalized)
	candidates := []string{
		replaceTokens(tokens, abbreviationExpansions),
		strings.Join(tokens, ""),
		replaceTokens(tokens, abbreviationContractions),
		normalized,
	}
	for _, candidate := range candidates {
		if candidate == "" || len(variants) == maxSearchVariants {
			continue
		}
		if !slices.ContainsFunc(variants, func(existing string) bool { return strings.EqualFold(existing, candidate) }) {
			variants = append(variants, candidate)
		}
	}
	return variants
}

// searchQueryForms returns the unique compact (normalized, space-stripped)
// forms of the variants, used for similarity scoring.
func searchQueryForms(variants []string) []string {
	forms := make([]string, 0, len(variants))
	seen := make(map[string]bool, len(variants))
	for _, variant := range variants {
		form := compactForm(variant)
		if form == "" || seen[form] {
			continue
		}
		seen[form] = true
		forms = append(forms, form)
	}
	return forms
}

// normalizeSearchQuery lowercases, strips diacritics and punctuation, expands
// "&" to "and", removes apostrophes, and collapses whitespace.
func normalizeSearchQuery(value string) string {
	lower := strings.ToLower(value)
	if !isASCII(lower) {
		folder := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
		if folded, _, err := transform.String(folder, lower); err == nil {
			lower = folded
		}
	}
	var builder strings.Builder
	builder.Grow(len(lower))
	for _, r := range lower {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
		case r == '\'' || r == '’':
			// apostrophes join their surroundings: "don't" -> "dont"
		case r == '&':
			builder.WriteString(" and ")
		default:
			builder.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	return true
}

func compactForm(value string) string {
	return strings.ReplaceAll(normalizeSearchQuery(value), " ", "")
}

func replaceTokens(tokens []string, replacements map[string]string) string {
	replaced := false
	out := make([]string, len(tokens))
	for i, token := range tokens {
		if replacement, ok := replacements[token]; ok {
			out[i] = replacement
			replaced = true
		} else {
			out[i] = token
		}
	}
	if !replaced {
		return ""
	}
	return strings.Join(out, " ")
}

func invertTokenMap(source map[string]string) map[string]string {
	inverted := make(map[string]string, len(source))
	for abbreviation, expansion := range source {
		inverted[expansion] = abbreviation
	}
	return inverted
}

// mergeSearchItems combines the primary results with variant results,
// deduplicating by media type and ID. Variant results must clear a minimum
// similarity to the query so a rewritten query cannot inject noise.
func mergeSearchItems(primary []tmdbSearchItem, extra [][]tmdbSearchItem, queryForms []string) []tmdbSearchItem {
	seen := make(map[string]bool, len(primary))
	merged := make([]tmdbSearchItem, 0, len(primary))
	add := func(item tmdbSearchItem, requireSimilarity bool) {
		switch item.MediaType {
		case "movie", "tv", "person":
		default:
			return
		}
		key := searchItemKey(item)
		if seen[key] {
			return
		}
		if requireSimilarity && bestSimilarity(mediaItemTitle(item.tmdbMediaItem, item.MediaType), queryForms) < minVariantSimilarity {
			return
		}
		seen[key] = true
		merged = append(merged, item)
	}
	for _, item := range primary {
		add(item, false)
	}
	for _, results := range extra {
		for _, item := range results {
			add(item, true)
		}
	}
	return merged
}

// limitVariantItems keeps every primary result, because later pages never
// repeat them, and the best searchPageSize results only a variant found.
func limitVariantItems(ranked []tmdbSearchItem, primary []tmdbSearchItem) []tmdbSearchItem {
	primaryKeys := make(map[string]bool, len(primary))
	for _, item := range primary {
		primaryKeys[searchItemKey(item)] = true
	}
	variantItems := 0
	return slices.DeleteFunc(ranked, func(item tmdbSearchItem) bool {
		if primaryKeys[searchItemKey(item)] {
			return false
		}
		variantItems++
		return variantItems > searchPageSize
	})
}

func searchItemKey(item tmdbSearchItem) string {
	return item.MediaType + ":" + strconv.Itoa(item.ID)
}

// rankSearchItems orders results by title similarity to the query blended
// with relative popularity. The sort is stable, so ties keep TMDB's order.
func rankSearchItems(items []tmdbSearchItem, queryForms []string) []tmdbSearchItem {
	maxPopularity := 0.0
	for _, item := range items {
		if item.Popularity != nil && *item.Popularity > maxPopularity {
			maxPopularity = *item.Popularity
		}
	}
	type scoredItem struct {
		item  tmdbSearchItem
		score float64
	}
	scored := make([]scoredItem, len(items))
	for i, item := range items {
		score := bestSimilarity(mediaItemTitle(item.tmdbMediaItem, item.MediaType), queryForms)
		if maxPopularity > 0 && item.Popularity != nil && *item.Popularity > 0 {
			score += popularityWeight * math.Log1p(*item.Popularity) / math.Log1p(maxPopularity)
		}
		scored[i] = scoredItem{item: item, score: score}
	}
	sort.SliceStable(scored, func(a, b int) bool {
		return scored[a].score > scored[b].score
	})
	ranked := make([]tmdbSearchItem, len(scored))
	for i, entry := range scored {
		ranked[i] = entry.item
	}
	return ranked
}

func bestSimilarity(title string, queryForms []string) float64 {
	compact := compactForm(title)
	best := 0.0
	for _, form := range queryForms {
		if similarity := stringSimilarity(form, compact); similarity > best {
			best = similarity
		}
	}
	return best
}

// stringSimilarity compares compact forms, so spacing and punctuation never
// affect the score. Bigram Dice similarity handles near-misses; prefix and
// containment matches get a floor so partial queries rank sensibly.
func stringSimilarity(query, title string) float64 {
	if query == "" || title == "" {
		return 0
	}
	if query == title {
		return 1
	}
	similarity := bigramDice(query, title)
	if len(query) < len(title) {
		ratio := float64(len(query)) / float64(len(title))
		if strings.HasPrefix(title, query) {
			similarity = math.Max(similarity, 0.75+0.25*ratio)
		} else if strings.Contains(title, query) {
			similarity = math.Max(similarity, 0.6+0.25*ratio)
		}
	}
	return similarity
}

func bigramDice(a, b string) float64 {
	aGrams := bigrams(a)
	bGrams := bigrams(b)
	if len(aGrams) == 0 || len(bGrams) == 0 {
		return 0
	}
	counts := make(map[string]int, len(aGrams))
	for _, gram := range aGrams {
		counts[gram]++
	}
	matches := 0
	for _, gram := range bGrams {
		if counts[gram] > 0 {
			counts[gram]--
			matches++
		}
	}
	return 2 * float64(matches) / float64(len(aGrams)+len(bGrams))
}

func bigrams(value string) []string {
	characters := []rune(value)
	if len(characters) < 2 {
		return nil
	}
	grams := make([]string, 0, len(characters)-1)
	for i := 0; i+1 < len(characters); i++ {
		grams = append(grams, string(characters[i:i+2]))
	}
	return grams
}

func mapSearchItems(items []tmdbSearchItem) []SearchResult {
	results := make([]SearchResult, 0, len(items))
	for _, item := range items {
		switch item.MediaType {
		case "person":
			results = append(results, SearchResult{
				ResultType:         "person",
				ID:                 item.ID,
				Title:              item.Name,
				ProfilePath:        stringPointer(item.ProfilePath),
				KnownForDepartment: stringPointer(item.KnownForDepartment),
			})
		case "movie", "tv":
			results = append(results, SearchResult{
				ResultType:        "media",
				ID:                item.ID,
				MediaType:         stringPointer(item.MediaType),
				Title:             mediaItemTitle(item.tmdbMediaItem, item.MediaType),
				ReleaseYear:       mediaItemReleaseYear(item.tmdbMediaItem, item.MediaType),
				PosterPath:        stringPointer(item.PosterPath),
				Rating10:          item.VoteAverage,
				CommunityScore100: communityScore100(item.VoteAverage),
				VoteCount:         item.VoteCount,
			})
		}
	}
	return results
}
