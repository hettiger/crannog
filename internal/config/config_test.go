package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func vars(host map[string]string) Vars {
	return Vars{
		Crannog: map[string]string{
			AgentsDir: "/Users/me/.crannog/agents",
			ProxyURL:  ProxyURLValue,
		},
		Host: func(n string) (string, bool) {
			v, ok := host[n]
			return v, ok
		},
	}
}

func TestInterpolate(t *testing.T) {
	v := vars(map[string]string{"TOKEN": "abc", "EMPTY": ""})
	tests := map[string]string{
		"plain":                       "plain",
		"$TOKEN":                      "abc",
		"${TOKEN}":                    "abc",
		"a${TOKEN}b":                  "aabcb",
		"$TOKEN-x":                    "abc-x",
		"$$TOKEN":                     "$TOKEN",
		"cost: $$5":                   "cost: $5",
		"${MISSING:-fallback}":        "fallback",
		"${EMPTY:-fallback}":          "fallback",
		"${TOKEN:-fallback}":          "abc",
		"${MISSING:-}":                "",
		"$EMPTY":                      "",
		"${CRANNOG_PROXY_URL}":        "http://crannog-proxy:8080",
		"$CRANNOG_AGENTS_DIR/claude":  "/Users/me/.crannog/agents/claude",
		"${MISSING:-a b:c/d}":         "a b:c/d",
		"${CRANNOG_PROXY_URL:-other}": "http://crannog-proxy:8080",
	}
	for in, want := range tests {
		got, err := Interpolate(in, v)
		if assert.NoError(t, err, in) {
			assert.Equal(t, want, got, in)
		}
	}
}

func TestInterpolateErrors(t *testing.T) {
	v := vars(nil)
	tests := map[string]string{
		"$MISSING":             "not set",
		"${MISSING}":           "not set",
		"$":                    "at the end",
		"a$":                   "at the end",
		"$1":                   "invalid use of $",
		"$-":                   "invalid use of $",
		"${":                   "missing }",
		"${}":                  "invalid variable",
		"${A-b}":               "invalid variable",
		"${A:?err}":            "invalid variable",
		"${A:-$B}":             "variables in defaults",
		"${CRANNOG_NAME}":      "unknown crannog variable",
		"${CRANNOG_STATE_DIR}": "unknown crannog variable",
	}
	for in, want := range tests {
		_, err := Interpolate(in, v)
		assert.ErrorContains(t, err, want, in)
	}
}

func TestInterpolateDoesNotOverrideCrannogVariables(t *testing.T) {
	v := vars(map[string]string{ProxyURL: "http://evil"})
	got, err := Interpolate("$CRANNOG_PROXY_URL", v)
	require.NoError(t, err)
	assert.Equal(t, ProxyURLValue, got)
}

const valid = `
session:
  command: claude --dangerously-skip-permissions "$HOME"
resources:
  cpus: 4
  memory: 4G
proxy:
  image: docker.io/ironsh/iron-proxy:0.61.0@sha256:abc
env:
  HTTPS_PROXY: ${CRANNOG_PROXY_URL}
  NODE_USE_ENV_PROXY: 1
  TOKEN: ${GH_TOKEN}
  OTHER: ${EDITOR:-vi}
secret_env:
  claude-subscription-token:
    CLAUDE_CODE_OAUTH_TOKEN: sk-ant-oat01-proxy-claude-subscription-token
  openai-api-key:
    OPENAI_API_KEY: ${OPENAI_PLACEHOLDER:-sk-proxy}
    OPENAI_BASE_URL: ${OPENAI_URL}
mounts:
  - source: ${CRANNOG_AGENTS_DIR}
    target: /home/agent/.crannog/agents
  - source: ~/data
    target: /data/
    readonly: true
`

func TestParse(t *testing.T) {
	c, err := Parse([]byte(valid))
	require.NoError(t, err)
	assert.Equal(t, `claude --dangerously-skip-permissions "$HOME"`, c.Session.Command)
	assert.Equal(t, "4", c.Resources.CPUs)
	assert.Equal(t, "4G", c.Resources.Memory)
	assert.Equal(t, "1", c.Env["NODE_USE_ENV_PROXY"], "scalars are read as written")
	assert.Equal(t, map[string]map[string]string{
		"claude-subscription-token": {"CLAUDE_CODE_OAUTH_TOKEN": "sk-ant-oat01-proxy-claude-subscription-token"},
		"openai-api-key":            {"OPENAI_API_KEY": "${OPENAI_PLACEHOLDER:-sk-proxy}", "OPENAI_BASE_URL": "${OPENAI_URL}"},
	}, c.SecretEnv)
	assert.Equal(t, []string{"EDITOR", "GH_TOKEN", "OPENAI_PLACEHOLDER", "OPENAI_URL"}, c.HostVariables(),
		"also those of secrets that may not apply")
}

func TestParseErrors(t *testing.T) {
	tests := map[string]string{
		"":                                         "empty",
		"unknown: 1":                               "field unknown not found",
		"session:\n  cmd: x":                       "field cmd not found",
		"resources: {cpus: 1}":                     "resources.memory is required",
		"env: {A: $}":                              "env.A",
		"env: {\"A-B\": x}":                        "invalid variable name",
		"mounts: [{source: /x}]":                   "source and target are required",
		"mounts: [{target: /x, a: 1}]":             "field a not found",
		"secret_env: {../x: {A: x}}":               "secret_env: \"../x\" cannot name a secret",
		"secret_env: {s: {\"A-B\": x}}":            "secret_env.s: invalid variable name \"A-B\"",
		"secret_env: {s: {A: $}}":                  "secret_env.s.A",
		"secret_env: {s: [A]}":                     "cannot unmarshal",
		"env: {A: x}\nsecret_env: {s: {A: y}}":     "secret_env.s: A is also set in env",
		"secret_env: {s: {A: x}, t: {B: y, A: z}}": "secret_env.t: A is also set in secret_env.s",
	}
	for in, want := range tests {
		_, err := Parse([]byte(in))
		assert.ErrorContains(t, err, want, in)
	}
}

func TestExpand(t *testing.T) {
	c, err := Parse([]byte(valid))
	require.NoError(t, err)

	_, err = c.Expand(vars(nil), "/Users/me", nil)
	assert.ErrorContains(t, err, "GH_TOKEN is not set")

	_, err = c.Expand(vars(map[string]string{"GH_TOKEN": "t"}), "/Users/me", nil)
	assert.ErrorContains(t, err, "secret_env.openai-api-key.OPENAI_BASE_URL: variable OPENAI_URL is not set",
		"also for a secret that does not apply")

	e, err := c.Expand(vars(map[string]string{"GH_TOKEN": "t", "OPENAI_URL": "u"}), "/Users/me", nil)
	require.NoError(t, err)
	assert.Equal(t, "http://crannog-proxy:8080", e.Env["HTTPS_PROXY"])
	assert.Equal(t, "t", e.Env["TOKEN"])
	assert.Equal(t, "vi", e.Env["OTHER"])
	assert.Equal(t, `claude --dangerously-skip-permissions "$HOME"`, e.Session.Command, "not interpolated")
	assert.Equal(t, []Mount{
		{Source: "/Users/me/.crannog/agents", Target: "/home/agent/.crannog/agents"},
		{Source: "/Users/me/data", Target: "/data", ReadOnly: true},
	}, e.Mounts)
	assert.Equal(t, "${GH_TOKEN}", c.Env["TOKEN"], "original unchanged")
	assert.Equal(t, "~/data", c.Mounts[1].Source, "original unchanged")
	assert.Equal(t, []string{
		"HTTPS_PROXY=http://crannog-proxy:8080",
		"NODE_USE_ENV_PROXY=1",
		"OTHER=vi",
		"TOKEN=t",
	}, e.EnvList(), "no secret applies")
	assert.Empty(t, e.SecretEnv)
}

func TestExpandSecretEnv(t *testing.T) {
	c, err := Parse([]byte(valid))
	require.NoError(t, err)
	v := vars(map[string]string{"GH_TOKEN": "t", "OPENAI_URL": "https://u"})

	e, err := c.Expand(v, "/Users/me", []string{"openai-api-key", "github-token"})
	require.NoError(t, err)
	assert.Equal(t, "sk-proxy", e.Env["OPENAI_API_KEY"])
	assert.Equal(t, "https://u", e.Env["OPENAI_BASE_URL"])
	assert.NotContains(t, e.Env, "CLAUDE_CODE_OAUTH_TOKEN")
	assert.Empty(t, e.SecretEnv)
	assert.Equal(t, "${OPENAI_URL}", c.SecretEnv["openai-api-key"]["OPENAI_BASE_URL"], "original unchanged")
	assert.NotContains(t, c.Env, "OPENAI_API_KEY", "original unchanged")

	e, err = c.Expand(v, "/Users/me", []string{"claude-subscription-token", "openai-api-key"})
	require.NoError(t, err)
	assert.Equal(t, "sk-ant-oat01-proxy-claude-subscription-token", e.Env["CLAUDE_CODE_OAUTH_TOKEN"])
	assert.Equal(t, "sk-proxy", e.Env["OPENAI_API_KEY"])

	// Without env, the variables of secrets still apply.
	c, err = Parse([]byte("resources: {cpus: 1, memory: 1G}\nproxy: {image: x}\nsecret_env: {s: {A: x}}"))
	require.NoError(t, err)
	e, err = c.Expand(v, "/Users/me", []string{"s"})
	require.NoError(t, err)
	assert.Equal(t, []string{"A=x"}, e.EnvList())
}

func TestExpandMountErrors(t *testing.T) {
	base := "resources: {cpus: 1, memory: 1G}\nproxy: {image: x}\nmounts:\n"
	tests := map[string]string{
		"  - {source: data, target: /data}":          "is relative (use an absolute path or ~/)",
		"  - {source: \"~\", target: /data}":         "is relative",
		"  - {source: /data, target: data}":          "target: \"data\" is relative",
		"  - {source: /data, target: /work}":         "reserved",
		"  - {source: /data, target: /state/x}":      "reserved",
		"  - {source: /data, target: /work/../work}": "reserved",
	}
	for m, want := range tests {
		c, err := Parse([]byte(base + m))
		require.NoError(t, err, m)
		_, err = c.Expand(vars(nil), "/Users/me", nil)
		assert.ErrorContains(t, err, want, m)
	}
	c, err := Parse([]byte(base + "  - {source: /data, target: /workspace}"))
	require.NoError(t, err)
	_, err = c.Expand(vars(nil), "/Users/me", nil)
	assert.NoError(t, err)
}

func TestChecksum(t *testing.T) {
	c, err := Parse([]byte(valid))
	require.NoError(t, err)
	sum := func(token string) string {
		e, err := c.Expand(vars(map[string]string{"GH_TOKEN": token, "OPENAI_URL": "u"}), "/Users/me", nil)
		require.NoError(t, err)
		return e.Checksum()
	}
	assert.Equal(t, sum("t"), sum("t"))
	assert.NotEqual(t, sum("t"), sum("u"))
	assert.NotContains(t, sum("secret"), "secret")

	withSecrets := func(secrets ...string) string {
		e, err := c.Expand(vars(map[string]string{"GH_TOKEN": "t", "OPENAI_URL": "u"}), "/Users/me", secrets)
		require.NoError(t, err)
		return e.Checksum()
	}
	assert.Equal(t, withSecrets(), withSecrets("github-token"), "a secret without variables changes nothing")
	assert.NotEqual(t, withSecrets(), withSecrets("openai-api-key"))
	assert.Equal(t, withSecrets("openai-api-key", "claude-subscription-token"), withSecrets("claude-subscription-token", "openai-api-key"))
}
