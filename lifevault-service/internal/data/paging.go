package data

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"lifevault-service/internal/paging"
)

// column is a repository-owned constant, never user input.
func applyPage(ctx context.Context, query *gorm.DB, column string, ascending bool) *gorm.DB {
	page, ok := paging.From(ctx)
	if !ok {
		return query
	}
	if page.After != nil {
		op := "<"
		if ascending {
			op = ">"
		}
		query = query.Where(fmt.Sprintf("(%s %s ?) OR (%s = ? AND id %s ?)", column, op, column, op), page.After.Time, page.After.Time, page.After.ID)
	}
	return query.Limit(page.Size + 1)
}
