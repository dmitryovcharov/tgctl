package catalog_test

import (
	"bytes"
	"testing"

	"tgctl/internal/catalog"
	"tgctl/internal/secretsink"
)

func TestMintDoneNotDelivery(t *testing.T) {
	err := catalog.AssertDeliveryDistinct(catalog.PhasePendingResult)
	if catalog.CodeOf(err) != catalog.CodeMintNotDelivery {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
	if err := catalog.AssertDeliveryDistinct(catalog.PhaseCompleted); err != nil {
		t.Fatal(err)
	}
}

func TestCollectorNoStdout(t *testing.T) {
	c := &secretsink.Collector{}
	var buf bytes.Buffer
	err := catalog.GuardCollectorStdout(&buf, c)
	if catalog.CodeOf(err) != catalog.CodeCollectorStdoutForbidden {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
	if err := catalog.GuardCollectorStdout(nil, c); err != nil {
		t.Fatal(err)
	}
	if err := c.Deliver("op-1", "Alpha_bot", "12345:abcdefghijklmnopqrstuvwxyz"); err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != 1 {
		t.Fatalf("items=%d", len(c.Items))
	}
}
