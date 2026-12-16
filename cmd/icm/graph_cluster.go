package main

import (
	"path/filepath"
	"sort"
	"strings"
)

// clusterGraph groups nodes with deterministic label propagation. It needs no
// model or network call. Labels use the dominant directory or top node name.
func clusterGraph(g *Graph, noLabel bool) {
	if len(g.Nodes) == 0 {
		g.Communities = nil
		return
	}
	adj := map[string]map[string]bool{}
	for _, n := range g.Nodes {
		adj[n.ID] = map[string]bool{}
	}
	for _, e := range g.Edges {
		if _, ok := adj[e.Source]; !ok {
			continue
		}
		if _, ok := adj[e.Target]; !ok {
			continue
		}
		adj[e.Source][e.Target] = true
		adj[e.Target][e.Source] = true
	}

	label := make(map[string]string, len(g.Nodes))
	for _, n := range g.Nodes {
		label[n.ID] = n.ID
	}
	ids := make([]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		ids = append(ids, n.ID)
	}
	sort.Strings(ids)

	for round := 0; round < 25; round++ {
		changed := false
		for _, id := range ids {
			neighbors := make([]string, 0, len(adj[id]))
			for nb := range adj[id] {
				neighbors = append(neighbors, nb)
			}
			if len(neighbors) == 0 {
				continue
			}
			sort.Strings(neighbors)
			counts := map[string]int{}
			for _, nb := range neighbors {
				counts[label[nb]]++
			}
			best := label[id]
			bestCount := counts[best]
			for _, candidate := range sortedMapKeys(counts) {
				if counts[candidate] > bestCount || (counts[candidate] == bestCount && candidate < best) {
					best = candidate
					bestCount = counts[candidate]
				}
			}
			if best != label[id] {
				label[id] = best
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	groups := map[string][]string{}
	for _, id := range ids {
		groups[label[id]] = append(groups[label[id]], id)
	}
	groupKeys := make([]string, 0, len(groups))
	for k := range groups {
		groupKeys = append(groupKeys, k)
	}
	sort.Slice(groupKeys, func(i, j int) bool {
		if len(groups[groupKeys[i]]) != len(groups[groupKeys[j]]) {
			return len(groups[groupKeys[i]]) > len(groups[groupKeys[j]])
		}
		return groupKeys[i] < groupKeys[j]
	})

	nodeMap := graphNodeMap(g)
	communities := make([]GraphCommunity, 0, len(groupKeys))
	usedLabels := map[string]int{}
	for i, key := range groupKeys {
		members := groups[key]
		sort.Strings(members)
		id := "community-" + itoaSimple(i+1)
		labelText := id
		if !noLabel {
			labelText = communityLabel(members, nodeMap)
			usedLabels[labelText]++
			if usedLabels[labelText] > 1 {
				labelText += " " + itoaSimple(usedLabels[labelText])
			}
		}
		for _, member := range members {
			if n := nodeMap[member]; n != nil {
				n.Community = id
			}
		}
		communities = append(communities, GraphCommunity{
			ID:      id,
			Label:   labelText,
			Size:    len(members),
			Members: members,
		})
	}
	g.Communities = communities
}

func sortedMapKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func communityLabel(members []string, nodes map[string]*GraphNode) string {
	dirs := map[string]int{}
	for _, id := range members {
		n := nodes[id]
		if n == nil || n.File == "" {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(n.File))
		if dir == "." || dir == "" {
			dir = "(root)"
		}
		dirs[dir]++
	}
	bestDir := ""
	bestCount := 0
	for _, dir := range sortedMapKeys(dirs) {
		if dirs[dir] > bestCount {
			bestDir = dir
			bestCount = dirs[dir]
		}
	}
	if bestDir != "" {
		return bestDir
	}
	// Fall back to the highest-degree member label.
	deg := map[string]int{}
	for _, id := range members {
		if n := nodes[id]; n != nil {
			deg[id] = 0
		}
	}
	best := ""
	for _, id := range members {
		n := nodes[id]
		if n == nil {
			continue
		}
		candidate := graphNodeDisplay(n)
		if best == "" || strings.ToLower(candidate) < strings.ToLower(best) {
			best = candidate
		}
	}
	if best == "" {
		return "community"
	}
	return best
}

func itoaSimple(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
