package cli

import (
	"bytes"
	"testing"
)

func TestNewRootCmd_HelpAndCompletionDoNotInitializeApp(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "root help command",
			args: []string{"help"},
		},
		{
			name: "subcommand help command",
			args: []string{"help", "ask"},
		},
		{
			name: "completion command",
			args: []string{"completion", "bash"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app = nil

			cmd := NewRootCmd()
			out := new(bytes.Buffer)
			cmd.SetOut(out)
			cmd.SetErr(out)
			cmd.SetArgs(tt.args)

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if app != nil {
				t.Fatal("Execute() initialized app for a metadata-only command")
			}
			if out.Len() == 0 {
				t.Fatal("Execute() produced no output")
			}
		})
	}
}
