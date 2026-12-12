package api

import (
	"os"
	"regexp"
	"testing"
)

// A typo in Rules would silently leave an operation unchecked.
func TestRulesNameRealOperations(t *testing.T) {
	src, err := os.ReadFile("gen/api.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	ops := map[string]bool{}
	for _, m := range regexp.MustCompile(`middleware\(handler, "(\w+)"\)`).FindAllStringSubmatch(string(src), -1) {
		ops[m[1]] = true
	}
	for op := range Rules {
		if !ops[op] {
			t.Errorf("Rules names %q, which is not an operation of the spec", op)
		}
	}
	for op := range Open {
		if !ops[op] {
			t.Errorf("Open names %q, which is not an operation of the spec", op)
		}
	}
	// TestEveryOperationIsChecked: a new operation is refused until someone puts it in Rules or Open.
	for op := range ops {
		if _, ruled := Rules[op]; ruled == Open[op] {
			t.Errorf("%q must be in exactly one of Rules and Open", op)
		}
	}
}
