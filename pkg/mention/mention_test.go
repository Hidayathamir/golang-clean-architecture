package mention_test

import (
	"strings"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/mention"
	"github.com/stretchr/testify/require"
)

func TestRegistrationHandle(t *testing.T) {
	for _, name := range []string{"Mira", "A.b_2", "박지민", "Åsa", "山田太郎", "सुमन"} {
		require.True(t, mention.ValidHandle(name), name)
		require.Equal(t, []string{strings.ToLower(name)}, mention.Extract("@"+name+"."), name)
	}
	for _, name := range []string{"", "a/b", "a b", "a-b", "name!", ".start", "end.", "@name", strings.Repeat("a", 101)} {
		require.False(t, mention.ValidHandle(name), name)
	}
}

func TestExtract(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "empty text",
			text: "",
			want: nil,
		},
		{
			name: "no mentions",
			text: "just a plain caption",
			want: nil,
		},
		{
			name: "single mention",
			text: "photo by @alice",
			want: []string{"alice"},
		},
		{
			name: "lowercased and deduplicated",
			text: "@Alice @alice @ALICE",
			want: []string{"alice"},
		},
		{
			name: "first seen order",
			text: "@bob then @alice",
			want: []string{"bob", "alice"},
		},
		{
			name: "periods and underscores",
			text: "@john.doe_1 hello @_private",
			want: []string{"john.doe_1", "_private"},
		},
		{
			name: "email is not a mention",
			text: "write to alice@example.com",
			want: nil,
		},
		{
			name: "trailing punctuation is not part of the handle",
			text: "hi @alice, and @bob.",
			want: []string{"alice", "bob"},
		},
		{
			name: "bare at is ignored",
			text: "@ @ @alice",
			want: []string{"alice"},
		},
		{
			name: "leading period is invalid",
			text: "@.hidden @ok",
			want: []string{"ok"},
		},
		{
			name: "mention at end of text",
			text: "thanks@alice",
			want: nil,
		},
		{
			name: "overlong handle is dropped",
			text: "@" + strings.Repeat("a", 101) + " @ok",
			want: []string{"ok"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, mention.Extract(tt.text))
		})
	}
}
