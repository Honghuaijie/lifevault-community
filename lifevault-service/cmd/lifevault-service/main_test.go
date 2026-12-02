package main

import "testing"

func TestSetTimeZone(t *testing.T) {
	if err := setTimeZone("Asia/Shanghai"); err != nil {
		t.Fatalf("setTimeZone() error = %v", err)
	}
}
