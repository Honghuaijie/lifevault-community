package storage

import (
	"strings"
	"testing"
)

func TestBuildObjectKeyUsesFixedOwnerEventPrefix(t *testing.T) {
	key := BuildObjectKey("lifevault/dev", 12, 34, "upload-001", "Summer Photo.JPG")
	want := "lifevault/dev/accounts/12/events/34/upload-001/original/summer-photo.jpg"
	if key != want {
		t.Fatalf("BuildObjectKey() = %q, want %q", key, want)
	}
}

func TestBuildObjectKeyRejectsTraversalAndSlashInjection(t *testing.T) {
	cases := []struct {
		name     string
		prefix   string
		uploadID string
		safeName string
	}{
		{name: "prefix traversal", prefix: "../escape", uploadID: "upload-001", safeName: "photo.jpg"},
		{name: "upload slash", prefix: "lifevault/dev", uploadID: "user/override", safeName: "photo.jpg"},
		{name: "name slash", prefix: "lifevault/dev", uploadID: "upload-001", safeName: "nested/photo.jpg"},
		{name: "name traversal", prefix: "lifevault/dev", uploadID: "upload-001", safeName: "../photo.jpg"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildObjectKey(tc.prefix, 12, 34, tc.uploadID, tc.safeName); got != "" {
				t.Fatalf("BuildObjectKey() = %q, want empty string", got)
			}
		})
	}
}

func TestBuildObjectKeyRejectsControlCharactersAndLongNames(t *testing.T) {
	longName := strings.Repeat("a", maxObjectComponentLength+1) + ".jpg"
	if got := BuildObjectKey("lifevault/dev", 12, 34, "upload-001", "bad\x00name.jpg"); got != "" {
		t.Fatalf("BuildObjectKey() with control char = %q, want empty string", got)
	}
	if got := BuildObjectKey("lifevault/dev", 12, 34, "upload-001", longName); got != "" {
		t.Fatalf("BuildObjectKey() with long name = %q, want empty string", got)
	}
}

func TestBuildObjectKeyAcceptsUnicodeComponentsUpToRuneLimit(t *testing.T) {
	unicode96 := strings.Repeat("你", maxObjectComponentLength)
	if got := BuildObjectKey("lifevault/dev", 12, 34, unicode96, unicode96); got == "" {
		t.Fatal("BuildObjectKey() = empty, want unicode components at rune limit")
	}
}

func TestBuildObjectKeyRejectsUnicodeComponentsBeyondRuneLimit(t *testing.T) {
	unicode97 := strings.Repeat("你", maxObjectComponentLength+1)
	if got := BuildObjectKey("lifevault/dev", 12, 34, unicode97, unicode97); got != "" {
		t.Fatalf("BuildObjectKey() = %q, want empty string", got)
	}
}

func TestBuildObjectKeyFallsBackToReadableName(t *testing.T) {
	key := BuildObjectKey("lifevault/dev", 12, 34, "upload-001", "%%%")
	if key == "" {
		t.Fatal("BuildObjectKey() = empty, want fallback name")
	}
	if !strings.HasSuffix(key, "/original/file") {
		t.Fatalf("BuildObjectKey() = %q, want fallback suffix", key)
	}
}
