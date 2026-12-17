package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
	"gopkg.in/yaml.v3"
)

func TestCIInitTemplatesAreValidYAMLWithTheRightRange(t *testing.T) {
	testutil.Setup(t)
	repo := testutil.Project(t, "p")
	cases := []struct{ provider, path, want string }{
		{"gitlab", ".gitlab-ci.yml", "CI_MERGE_REQUEST_DIFF_BASE_SHA"},
		{"bitbucket", "bitbucket-pipelines.yml", "BITBUCKET_PR_DESTINATION_COMMIT"},
		{"azure", "azure-pipelines.yml", "SYSTEM_PULLREQUEST_TARGETBRANCHNAME"},
	}
	for _, tc := range cases {
		code, out := run(t, repo, "ci", "init", "--provider", tc.provider, "--tag", "v0.4.0")
		if code != 0 {
			t.Fatalf("%s: %s", tc.provider, out)
		}
		var doc any
		if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("%s is not valid yaml: %v\n%s", tc.provider, err, out)
		}
		if !strings.Contains(out, tc.want) || !strings.Contains(out, "--version v0.4.0") || hasDash(out) {
			t.Fatalf("%s template wrong:\n%s", tc.provider, out)
		}
	}
	if code, out := run(t, repo, "ci", "init", "--provider", "svn"); code == 0 || !strings.Contains(out, "gitlab") {
		t.Fatalf("an unknown provider must fail and list the choices: %d %s", code, out)
	}
}

func TestCIInitWriteUsesTheProviderPathAndKeepsExistingFiles(t *testing.T) {
	testutil.Setup(t)
	repo := testutil.Project(t, "p")
	if code, out := run(t, repo, "ci", "init", "--provider", "gitlab", "--write"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".gitlab-ci.yml")); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, repo, "ci", "init", "--provider", "gitlab", "--write"); code == 0 || !strings.Contains(out, "already exists") {
		t.Fatalf("must not overwrite: %d %s", code, out)
	}
}

func TestCICheckWritesSARIFEvenWhenBlocked(t *testing.T) {
	testutil.Setup(t)
	repo := testutil.Project(t, "p")
	ciCommit(t, repo, "README.md", "hello\n", "docs: first")
	base := ciHead(t, repo)
	ciCommit(t, repo, "pkg/.incognito/plan.md", "private\n", "docs: oops")
	out := filepath.Join(t.TempDir(), "out.sarif")
	if code, o := run(t, repo, "ci", "check", "--range", base+"..HEAD", "--sarif", out); code != 2 {
		t.Fatalf("want exit 2, got %d %s", code, o)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				RuleIndex int    `json:"ruleIndex"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
				Fingerprints map[string]string `json:"partialFingerprints"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatalf("bad sarif: %v\n%s", err, data)
	}
	if log.Version != "2.1.0" || len(log.Runs) != 1 || len(log.Runs[0].Results) != 1 {
		t.Fatalf("shape: %s", data)
	}
	r := log.Runs[0].Results[0]
	if r.RuleID != "notes-path" || r.Level != "error" || r.Locations[0].PhysicalLocation.ArtifactLocation.URI != "pkg/.incognito/plan.md" {
		t.Fatalf("result: %+v", r)
	}
	if r.Fingerprints["incognitoFindingId/v1"] == "" {
		t.Fatal("results carry the finding id as a fingerprint")
	}
	if log.Runs[0].Tool.Driver.Rules[r.RuleIndex].ID != r.RuleID {
		t.Fatal("ruleIndex must point at the rule")
	}
	if strings.Contains(string(data), "private") && strings.Contains(string(data), "private\\n") {
		t.Fatal("sarif must not carry file text")
	}
}
