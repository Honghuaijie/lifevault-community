package storage

import (
	"context"
	"fmt"
	"strings"
)

// PrefixStorage only lists v2 derivative prefixes, never an arbitrary bucket.
type PrefixStorage interface {
	ListDerivatives(context.Context, string, string) ([]ObjectInfo, string, error)
}

func DeleteMediaDerivatives(ctx context.Context, objects ObjectStorage, original string) error {
	index := strings.LastIndex(original, "/original/")
	if index < 0 {
		return nil
	} // legacy objects have no v2 directory
	prefix := original[:index] + "/derived/v2/"
	lister, ok := objects.(PrefixStorage)
	if !ok {
		return fmt.Errorf("derivative listing unavailable")
	}
	marker := ""
	for {
		entries, next, err := lister.ListDerivatives(ctx, prefix, marker)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.ObjectKey, prefix) {
				return fmt.Errorf("unexpected derivative prefix")
			}
			if err := objects.DeleteObject(ctx, entry.ObjectKey); err != nil {
				return err
			}
		}
		if next == "" {
			return nil
		}
		if next == marker {
			return fmt.Errorf("nonadvancing derivative page")
		}
		marker = next
	}
}
