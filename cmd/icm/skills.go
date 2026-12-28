package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Read-only inventory of agent skills installed on this machine, plus an
// explicit diff and copy with backup. Skill text is treated as untrusted data:
// nothing here follows instructions from a skill file.

type skillInfo struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
	Bytes   int    `json:"bytes"`
	Hash    string `json:"hash"`
}

func (a *app) skillRoots(root string) []struct{ Source, Dir string } {
	home, _ := a.homeDir()
	var out []struct{ Source, Dir string }
	if home != "" {
		out = append(out,
			struct{ Source, Dir string }{"claude", filepath.Join(home, ".claude", "skills")},
			struct{ Source, Dir string }{"codex", filepath.Join(home, ".codex", "skills")},
			struct{ Source, Dir string }{"agents", filepath.Join(home, ".agents", "skills")},
		)
	}
	if root != "" && root != home {
		out = append(out,
			struct{ Source, Dir string }{"project-claude", filepath.Join(root, ".claude", "skills")},
			struct{ Source, Dir string }{"project-codex", filepath.Join(root, ".codex", "skills")},
			struct{ Source, Dir string }{"project-agents", filepath.Join(root, ".agents", "skills")},
		)
	}
	return out
}

func frontMatterValue(content, key string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			break
		}
		k, v, ok := strings.Cut(lines[i], ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

func skillHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:12]
}

// scanSkills finds every <skills-dir>/<name>/SKILL.md.
func (a *app) scanSkills(root string) []skillInfo {
	var out []skillInfo
	for _, r := range a.skillRoots(root) {
		entries, err := a.fs.ReadDir(r.Dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(r.Dir, e.Name())
			p := filepath.Join(dir, "SKILL.md")
			data, err := a.fs.ReadFile(p)
			if err != nil {
				continue
			}
			info := skillInfo{Name: e.Name(), Source: r.Source, Path: p, Version: frontMatterValue(string(data), "version"), Bytes: len(data), Hash: skillHash(data)}
			if n := frontMatterValue(string(data), "name"); n != "" {
				info.Name = n
			}
			out = append(out, info)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Source < out[j].Source
	})
	return out
}

func (a *app) findSkill(root, name string) ([]skillInfo, error) {
	var out []skillInfo
	for _, s := range a.scanSkills(root) {
		if strings.EqualFold(s.Name, name) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("skill not found: %s", name)
	}
	return out, nil
}

const maxSkillBytes = 256 * 1024

// readSkillContent returns the capped SKILL.md text and whether it was cut.
func (a *app) readSkillContent(s skillInfo) (string, bool, error) {
	data, err := a.fs.ReadFile(s.Path)
	if err != nil {
		return "", false, err
	}
	if len(data) > maxSkillBytes {
		return string(data[:maxSkillBytes]), true, nil
	}
	return string(data), false, nil
}

// diffSkill returns a readable line diff between two copies of a skill.
func (a *app) diffSkill(root, name, fromSource, toSource string) (string, error) {
	copies, err := a.findSkill(root, name)
	if err != nil {
		return "", err
	}
	var from, to *skillInfo
	for i := range copies {
		if fromSource == "" || copies[i].Source == fromSource {
			if from == nil {
				from = &copies[i]
			}
		}
		if toSource != "" && copies[i].Source == toSource {
			to = &copies[i]
		} else if toSource == "" && copies[i].Source != from.Source && to == nil {
			to = &copies[i]
		}
	}
	if from == nil || to == nil {
		return "", fmt.Errorf("skill %q needs two copies to diff (found %d)", name, len(copies))
	}
	a1, _, err := a.readSkillContent(*from)
	if err != nil {
		return "", err
	}
	a2, _, err := a.readSkillContent(*to)
	if err != nil {
		return "", err
	}
	if a1 == a2 {
		return fmt.Sprintf("%s: %s and %s are identical (%s)\n", name, from.Source, to.Source, from.Hash), nil
	}
	la, lb := strings.Split(a1, "\n"), strings.Split(a2, "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s (%s %s)\n+++ %s (%s %s)\n", from.Source, from.Path, from.Hash, to.Source, to.Path, to.Hash)
	maxLen := len(la)
	if len(lb) > maxLen {
		maxLen = len(lb)
	}
	for i := 0; i < maxLen; i++ {
		var x, y string
		if i < len(la) {
			x = la[i]
		}
		if i < len(lb) {
			y = lb[i]
		}
		if x == y {
			continue
		}
		if x != "" {
			fmt.Fprintf(&b, "- %s\n", x)
		}
		if y != "" {
			fmt.Fprintf(&b, "+ %s\n", y)
		}
	}
	return b.String(), nil
}

// syncSkill copies one skill into another source folder (same folder name).
// It never overwrites a differing file without write=true, and keeps a .bak
// copy when it changes an existing file.
func (a *app) syncSkill(root, name, fromSource, toSource string, write bool) (string, error) {
	copies, err := a.findSkill(root, name)
	if err != nil {
		return "", err
	}
	var from *skillInfo
	var destDir string
	for i := range copies {
		if copies[i].Source == fromSource {
			from = &copies[i]
		}
	}
	if from == nil {
		return "", fmt.Errorf("skill %q has no copy in source %q", name, fromSource)
	}
	for _, r := range a.skillRoots(root) {
		if r.Source == toSource {
			destDir = filepath.Join(r.Dir, filepath.Base(filepath.Dir(from.Path)))
		}
	}
	if destDir == "" {
		return "", fmt.Errorf("unknown target source %q (use claude, codex, agents, project-claude, project-codex, or project-agents)", toSource)
	}
	data, _, err := a.readSkillContent(*from)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, "SKILL.md")
	existing, readErr := a.fs.ReadFile(dest)
	if readErr == nil && string(existing) == data {
		return fmt.Sprintf("%s is already identical in %s\n", name, toSource), nil
	}
	if !write {
		return fmt.Sprintf("plan: copy %s (%s %s) -> %s. Re-run with --write to apply.\n", name, from.Source, from.Hash, dest), nil
	}
	if readErr == nil {
		bak := fmt.Sprintf("%s.bak-%s", dest, a.now().Format("20060102-150405"))
		if err := a.writeFileAtomic(bak, existing, 0o644); err != nil {
			return "", err
		}
	}
	if err := a.writeFileAtomic(dest, []byte(data), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("copied %s to %s\n", name, dest), nil
}
