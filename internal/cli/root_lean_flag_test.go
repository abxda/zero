package cli

import (
	"reflect"
	"testing"
)

func TestSplitLeadingRootFlagsTakesLeanInAnyOrder(t *testing.T) {
	for _, args := range [][]string{
		{"--lean"},
		{"--lean", "--allow-escalation"},
		{"--allow-escalation", "--lean", "--add-dir", "/tmp/x"},
		{"--add-dir", "/tmp/x", "--lean", "exec", "hello"},
	} {
		flags, _, err := splitLeadingRootFlags(args)
		if err != nil {
			t.Fatalf("splitLeadingRootFlags(%v): %v", args, err)
		}
		if !flags.lean {
			t.Errorf("splitLeadingRootFlags(%v) did not set lean", args)
		}
	}
	flags, rest, err := splitLeadingRootFlags([]string{"exec", "--lean", "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if flags.lean || len(rest) != 3 {
		t.Errorf("a --lean after the subcommand belongs to the subcommand: flags=%+v rest=%v", flags, rest)
	}
	if _, _, err := splitLeadingRootFlags([]string{"--lean=false"}); err == nil {
		t.Error("--lean=false must be rejected, not treated as lean")
	}
}

func TestRootFlagArgsForwardsLeanToExec(t *testing.T) {
	got := rootFlagArgs(nil, false, true)
	if !reflect.DeepEqual(got, []string{"--lean"}) {
		t.Errorf("rootFlagArgs = %v, want [--lean]", got)
	}
	if got := rootFlagArgs(nil, false, false); len(got) != 0 {
		t.Errorf("rootFlagArgs without lean = %v, want none", got)
	}
}
