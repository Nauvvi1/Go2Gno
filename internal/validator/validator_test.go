package validator

import (
	"context"
	"go2gno/internal/converter"
	"testing"
)

func TestHonestStatus(t *testing.T) {
	v := New("off")
	if x := v.Validate(context.Background(), converter.Result{}); x.Status != "unavailable" {
		t.Fatal(x)
	}
	if x := v.Validate(context.Background(), converter.Result{Errors: 1}); x.Status != "blocked" {
		t.Fatal(x)
	}
}
