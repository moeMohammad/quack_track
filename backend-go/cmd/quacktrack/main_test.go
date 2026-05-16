package main

import (
	"slices"
	"testing"
)

func TestDefaultConfigPathsUseBackendGoEnv(t *testing.T) {
	paths := defaultConfigPaths()
	for _, forbidden := range []string{"backend/.env", "../backend/.env"} {
		if slices.Contains(paths, forbidden) {
			t.Fatalf("defaultConfigPaths() = %#v, should not read old backend env path %q", paths, forbidden)
		}
	}
	for _, required := range []string{".env", "backend-go/.env", "../backend-go/.env"} {
		if !slices.Contains(paths, required) {
			t.Fatalf("defaultConfigPaths() = %#v, missing %q", paths, required)
		}
	}
}
