package handlers

import (
	"encoding/json"
	"testing"
)

func TestParseOptionalJSONInt(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr bool
	}{
		{
			name:  "empty string",
			input: `""`,
			want:  0,
		},
		{
			name:  "null",
			input: `null`,
			want:  0,
		},
		{
			name:  "number",
			input: `123`,
			want:  123,
		},
		{
			name:  "number as string",
			input: `"456"`,
			want:  456,
		},
		{
			name:    "invalid string",
			input:   `"abc"`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseOptionalJSONInt(json.RawMessage(tc.input))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, got)
			}
		})
	}
}
