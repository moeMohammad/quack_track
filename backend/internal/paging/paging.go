// Package paging holds the zero-based page envelope and arithmetic shared by the domain services.
package paging

type Page[T any] struct {
	Content       []T   `json:"content"`
	Page          int   `json:"page"`
	Size          int   `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
	Last          bool  `json:"last"`
}

// maxPage is past any real list, and keeps page*size from overflowing.
const maxPage = 1_000_000

func Clamp(page int, size int, defaultSize int, maxSize int) (int, int) {
	if size <= 0 {
		size = defaultSize
	}
	return min(max(page, 0), maxPage), min(size, maxSize)
}

func TotalPages(total int64, size int) int {
	return int((total + int64(size) - 1) / int64(size))
}

func New[T any](content []T, page int, size int, total int64) Page[T] {
	totalPages := TotalPages(total, size)
	return Page[T]{
		Content:       content,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          page+1 >= totalPages,
	}
}

// Window never returns nil, so an out-of-range page still encodes as [].
func Window[T any](items []T, limit int, offset int) []T {
	if offset >= len(items) {
		return []T{}
	}
	return items[offset:min(offset+limit, len(items))]
}
