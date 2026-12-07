package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Arguments and flags are checked before anything runs.
func TestSecretArgs(t *testing.T) {
	assert.ErrorContains(t, execute(t, "secret", "set"), "accepts between 1 and 2 arg(s)")
	assert.EqualError(t, execute(t, "secret", "set", "x", "feature/x"), "a branch needs --crannog (-c)")
	assert.EqualError(t, execute(t, "secret", "unset", "x", "feature/x", "-r"), "a branch needs --all (-a) or --crannog (-c)")
	assert.EqualError(t, execute(t, "secret", "unset", "x", "feature/x", "-g"), "a branch needs --all (-a) or --crannog (-c)")
	assert.ErrorContains(t, execute(t, "secret", "set", "x", "-g", "-r"), "if any flags in the group [global repository crannog] are set none of the others can be")
	assert.ErrorContains(t, execute(t, "secret", "unset", "x", "-c", "-a"), "none of the others can be")
	assert.ErrorContains(t, execute(t, "secret", "set", "x", "-g", "-c"), "none of the others can be")
	assert.ErrorContains(t, execute(t, "secret", "list", "a", "b"), "accepts at most 1 arg(s)")
	assert.NoError(t, secretArgs(secretUnsetCmd, []string{"x", "feature/x"}), "unset defaults to --all, which takes a branch")
}
