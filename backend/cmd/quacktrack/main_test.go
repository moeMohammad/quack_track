package main

import (
	"slices"
	"testing"
)

func TestDefaultConfigPathsUseBackendEnv(t *testing.T) {
	paths := defaultConfigPaths()
	for _, forbidden := range []string{"backend-go/.env", "../backend-go/.env", "legacy/backend/.env", "../legacy/backend/.env"} {
		if slices.Contains(paths, forbidden) {
			t.Fatalf("defaultConfigPaths() = %#v, should not read legacy backend env path %q", paths, forbidden)
		}
	}
	for _, required := range []string{".env", "backend/.env", "../backend/.env"} {
		if !slices.Contains(paths, required) {
			t.Fatalf("defaultConfigPaths() = %#v, missing %q", paths, required)
		}
	}
}
