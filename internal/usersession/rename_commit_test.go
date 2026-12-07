//go:build unix

package usersession

import (
	"strings"
	"testing"
)

func TestCommitSessionRename_RefuseReplacePath(t *testing.T) {
	err := commitSessionRename(-1, "tmp", "base", false)
	if err == nil {
		t.Fatal("expectAbsent=false Must refuse: plain rename cannot preserve destination identity")
	}
	if !strings.Contains(err.Error(), "identity cannot be preserved") {
		t.Fatalf("want identity-preserve refuse, got %v", err)
	}
}
