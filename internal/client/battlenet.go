package client

import "os"

// BattleNet describes a detected Battle.net desktop installation.
type BattleNet struct {
	Path string
}

// DiscoverBattleNet looks for Battle.net in the usual install locations.
func DiscoverBattleNet() (BattleNet, bool) {
	return discoverBattleNetIn(installRoots())
}

func discoverBattleNetIn(roots []string) (BattleNet, bool) {
	for _, root := range roots {
		for _, candidate := range battleNetPaths(root) {
			if _, err := os.Stat(candidate); err == nil {
				return BattleNet{Path: candidate}, true
			}
		}
	}
	return BattleNet{}, false
}
