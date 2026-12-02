package paging

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

const MaxSize = 100
const DefaultSize = 50

var ErrInvalidPage = errors.New("invalid page size or token")

type Cursor struct {
	Time time.Time `json:"t"`
	ID   int32     `json:"i"`
}
type Page struct {
	Size  int
	After *Cursor
}
type contextKey struct{}

func With(ctx context.Context, size int32, token string) (context.Context, error) {
	if size < 0 || size > MaxSize {
		return nil, ErrInvalidPage
	}
	if size == 0 {
		size = DefaultSize
	}
	page := Page{Size: int(size)}
	if token != "" {
		if len(token) > 512 {
			return nil, ErrInvalidPage
		}
		bytes, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil {
			return nil, ErrInvalidPage
		}
		var cursor Cursor
		if err := json.Unmarshal(bytes, &cursor); err != nil || cursor.Time.IsZero() || cursor.ID <= 0 {
			return nil, ErrInvalidPage
		}
		page.After = &cursor
	}
	return context.WithValue(ctx, contextKey{}, page), nil
}

func From(ctx context.Context) (Page, bool) {
	page, ok := ctx.Value(contextKey{}).(Page)
	return page, ok
}

// Trim returns one bounded page and a cursor for the next page. Callers pass
// the timestamp and ID of the last kept record, matching their query order.
func Trim[T any](ctx context.Context, items []T, key func(T) (time.Time, int32)) ([]T, string) {
	page, ok := From(ctx)
	if !ok || len(items) <= page.Size {
		return items, ""
	}
	items = items[:page.Size]
	timestamp, id := key(items[len(items)-1])
	encoded, _ := json.Marshal(Cursor{Time: timestamp, ID: id})
	return items, base64.RawURLEncoding.EncodeToString(encoded)
}
