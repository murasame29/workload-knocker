package config

import (
	"slices"
	"strings"
	"testing"
)

func TestGitOpsManagers(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  string
		want []string
	}{
		{"unset", "", []string{"argocd-controller", "kustomize-controller", "helm-controller"}},
		{"blank", "  ", []string{"argocd-controller", "kustomize-controller", "helm-controller"}},
		{"custom", "flux, other ,,", []string{"flux", "other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITOPS_MANAGERS", tc.env)
			if got := GitOpsManagers(); !slices.Equal(got, tc.want) {
				t.Errorf("GitOpsManagers = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoadEnv_RejectsSharedNightlyToken(t *testing.T) {
	t.Setenv("API_TOKEN", "same")
	t.Setenv("NIGHTLY_STOP_TOKEN", "same")
	if _, err := LoadEnv(); err == nil || !strings.Contains(err.Error(), "NIGHTLY_STOP_TOKEN") {
		t.Errorf("LoadEnv err = %v, want NIGHTLY_STOP_TOKEN rejection", err)
	}
}
