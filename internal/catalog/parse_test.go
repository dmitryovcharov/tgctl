package catalog_test

import (
	"testing"

	"tgctl/internal/catalog"
)

func TestLoadUnknownTopKey(t *testing.T) {
	_, err := catalog.LoadJSONBytes([]byte(`{"bots":[{"name":"A","username":"Alpha_bot"}],"extra":1}`))
	if catalog.CodeOf(err) != catalog.CodeUnknownKey {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestLoadEmptyBots(t *testing.T) {
	_, err := catalog.LoadJSONBytes([]byte(`{"bots":[]}`))
	if catalog.CodeOf(err) != catalog.CodeInvalidArgs {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestLoadRowUnknownKey(t *testing.T) {
	_, err := catalog.LoadJSONBytes([]byte(`{"bots":[{"name":"A","username":"Alpha_bot","token":"x"}]}`))
	if catalog.CodeOf(err) != catalog.CodeUnknownKey {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	_, err := catalog.LoadJSONBytes([]byte(`{`))
	if catalog.CodeOf(err) != catalog.CodeInvalidArgs {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}
