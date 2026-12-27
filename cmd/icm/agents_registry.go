package main

import (
	"encoding/json"
	"fmt"
)

const repoLockRelPath = "graphify-out/.icm.lock"

type agentDef struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Harness     string   `json:"harness"`
	PrimaryRule string   `json:"primaryRule"`
	Rules       []string `json:"rules"`
}

type agentRegistry struct {
	Version       int        `json:"version"`
	SharedRules   []string   `json:"sharedRules"`
	DefaultTools  []string   `json:"defaultTools"`
	MinCliVersion string     `json:"minCliVersion"`
	Agents        []agentDef `json:"agents"`
}

func loadAgentRegistry() agentRegistry {
	var reg agentRegistry
	data, err := embeddedFS.ReadFile("agents.json")
	if err != nil {
		return reg
	}
	if err := json.Unmarshal(data, &reg); err != nil {
		return agentRegistry{}
	}
	return reg
}

func registryPrimaryRule(harness string) string {
	reg := loadAgentRegistry()
	for _, agent := range reg.Agents {
		if agent.Harness == harness && agent.PrimaryRule != "" {
			return agent.PrimaryRule
		}
	}
	return ""
}

func registryRulePaths() []string {
	reg := loadAgentRegistry()
	if len(reg.SharedRules) > 0 {
		return reg.SharedRules
	}
	return []string{
		"AGENTS.md",
		"ICM_RULES.md",
		"CLAUDE.md",
		"GEMINI.md",
		"SKILL.md",
		"HARNESSES.md",
		cursorRulePath,
		copilotInstructionsPath,
	}
}

// withRepoMutationLock serializes rule-file, init, connect, graph, and MCP
// config changes with one repository lock. The lock file includes PID, time,
// and token; stale locks are reclaimed by acquireLock.
func (a *app) withRepoMutationLock(root string, fn func() int) int {
	lock, err := a.acquireLock(root, repoLockRelPath, autoLockMaxAge)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	defer a.releaseAutoLock(lock)
	return fn()
}

// acquireRepoMutationLock takes the same repository lock for callers that
// return errors instead of exit codes.
func (a *app) acquireRepoMutationLock(root string) (autoLock, error) {
	return a.acquireLock(root, repoLockRelPath, autoLockMaxAge)
}
