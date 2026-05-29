package webhook

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	botsdk "github.com/hellopoisonx/aim/bot_sdk"
)

func TestExtractAttachmentID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "aim attachment payload",
			content: `{"type":"aim.attachment.v1","file_id":"file-123","name":"report.pdf"}`,
			want:    "file-123",
		},
		{
			name:    "nested attachments payload",
			content: `{"attachments":[{"file_id":"file-456","name":"report.pdf"}]}`,
			want:    "file-456",
		},
		{
			name:    "plain file id fallback",
			content: "file-789",
			want:    "file-789",
		},
		{
			name:    "unsupported json payload",
			content: `{"type":"unknown"}`,
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := extractAttachmentID(tt.content)
			if got != tt.want {
				t.Fatalf("extractAttachmentID() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExtractAttachmentName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		fileID  string
		want    string
	}{
		{
			name:    "aim attachment payload name",
			content: `{"type":"aim.attachment.v1","file_id":"file-123","name":"report.pdf"}`,
			fileID:  "file-123",
			want:    "report.pdf",
		},
		{
			name:    "nested attachment payload name",
			content: `{"attachments":[{"file_id":"file-456","file_name":"notes.md"}]}`,
			fileID:  "file-456",
			want:    "notes.md",
		},
		{
			name:    "fallback to file id",
			content: `{"type":"aim.attachment.v1","file_id":"file-789"}`,
			fileID:  "file-789",
			want:    "file-789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := extractAttachmentName(tt.content, tt.fileID)
			if got != tt.want {
				t.Fatalf("extractAttachmentName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsAttachmentDownloadPermissionError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "missing attachment action code",
			err: &botsdk.APIError{
				StatusCode: http.StatusForbidden,
				Code:       40310,
				Message:    "token missing action",
			},
			want: true,
		},
		{
			name: "wrapped forbidden response",
			err: fmt.Errorf("authorize attachment download: %w", &botsdk.APIError{
				StatusCode: http.StatusForbidden,
				Message:    "forbidden",
			}),
			want: true,
		},
		{
			name: "non forbidden api error",
			err: &botsdk.APIError{
				StatusCode: http.StatusInternalServerError,
				Message:    "internal error",
			},
			want: false,
		},
		{
			name: "plain error",
			err:  errors.New("network error"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := isAttachmentDownloadPermissionError(tt.err)
			if got != tt.want {
				t.Fatalf("isAttachmentDownloadPermissionError() = %t, want %t", got, tt.want)
			}
		})
	}
}
