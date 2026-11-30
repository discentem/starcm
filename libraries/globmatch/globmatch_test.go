package globmatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"jj", "jj", true},
		{"jj", "dist/jj", false},
		{"**/jj", "jj", true},
		{"**/jj", "dist/linux/jj", true},
		{"**/jj", "dist/linux/jj.exe", false},
		{"*/terraform", "terraform-1.17/terraform", true},
		{"*/terraform", "terraform", false},
		{"*/terraform", "a/b/terraform", false},
		{"tool-*/tool", "tool-1.0/tool", true},
		{"**/bin/tool", "x/y/bin/tool", true},
		{"**/bin/tool", "bin/tool", true},
		{"**", "anything/at/all", true},
		{"a/**", "a", true},
		{"a/**", "a/b/c", true},
		{"a/**/z", "a/z", true},
		{"a/**/z", "a/b/c/z", true},
		{"a/**/z", "a/b/c/y", false},
		{"jj-v?.?/jj", "jj-v1.2/jj", true},
		{"[a-c]*/tool", "bar/tool", true},
		{"[a-c]*/tool", "zoo/tool", false},
		{`we\*ird`, "we*ird", true},
		{`we\*ird`, "weird", false},
	} {
		got, err := Match(c.pattern, c.name)
		require.NoError(t, err, c.pattern)
		assert.Equal(t, c.want, got, "%q vs %q", c.pattern, c.name)
	}
}

func TestMalformed(t *testing.T) {
	_, err := Match("[a-", "x")
	assert.Error(t, err)
	assert.Error(t, Validate("ok/[/x"))
	assert.NoError(t, Validate("**/ok/*"))
}
