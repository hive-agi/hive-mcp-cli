// Copyright 2026 hive-agi
// SPDX-License-Identifier: MIT

package skill

// knownHashes lists, per shipped skill name, the sha256 of every body hive
// has EVER shipped for it, other than the current embedded one.
//
// It is the upgrade path for installs made before the manifest existed. An
// older `hive guide --install` wrote ~/.claude/skills/<name>/SKILL.md with no
// .hive-skills.json beside it, so the no-clobber rule alone would call every
// one of those files "not ours" and leave the user on a stale guide forever.
// A file with no manifest entry whose hash is in this list is byte-for-byte
// something hive itself wrote, so it is hive-owned: replaced, and recorded.
// Anything else without an entry is still diverged.
//
// Taken from git history (every revision of the file, from its first commit):
//
//	guides: hive-mcp-cli internal/skill/guides/<name>/SKILL.md, including
//	        every body before cli#4 (ae15e8d) changed the descriptions.
//	pack:   hive-mcp resources/hive-mcp/skills/<name>/SKILL.md, i.e. the
//	        pre-#875 bodies with primer:/memory: front matter (8ed14be9, the
//	        copies cli#5 first embedded at bf9b236) and the cbaa9fc1
//	        hive-getting-started superseded by 5cd15782.
//
// When a shipped body changes, append the OLD body's hash here in the same
// commit; TestKnownHashesNeverIncludeTheCurrentBody keeps the current one out.
var knownHashes = map[string][]string{
	"hive-mcp-setup": {
		"116b679fa35dfbac1eadaead30f844e834725c623fb8a77c0d72244878af1d0f", // d57c461
		"398eb8c741ca66e3d453ac4d1b407c58862f1ca4e9bb17df9813f549add4909e", // 7363141
		"4c22a3baf9535c15dc09e62dc547ee1d32529657613c393c2f90692672ea3177", // fe42601
		"82335a71fe8c93d1fb722fd4a0c2692773e3d938108b52c7e38eeb4b3b4fc179", // 6abcba9
		"c941225a73362d90a11d9b3a5d46862b5e4a7c2cd03555909ea0e621015210b7", // 18ae580
		"ffad054a36e925091888fd6d87a8c6f9dfe3dfd4ad29b6409427cb5728c14670", // 55205ce (pre cli#4)
	},
	"hive-store": {
		"2ae638e38f4caeca0bd270f689312d61c5c9b702d103c8d7a5289bf7df482b2a", // 6abcba9
		"3ae2c1833c3c44dcb53eb0af468aaf032970463e06cf478ff09ff3fecf9aa9b2", // 3fb6d58 (pre cli#4)
		"5520af908827e7e6cc8558901e19fb415c6573ea0d2cf48da810e9ee7a984a4e", // d57c461
		"5ca4b14c24026741f95785bd6772db3db995b6e2539eb01264c5ab790d758961", // 18ae580
	},
	"tools-tour":           {"458cf35fa223e5aab32353c37b09471861364259adcb6d0c54cef9eed3e5fd18"}, // pre-#875
	"carto-editing":        {"cae771a77529de92c477c6644e57ef4b3fe90b862ea57591b652ca3bd19e33a7"}, // pre-#875
	"repl-and-ports":       {"3b447ba6c45f31e5fc38609a5c1153a8d38461f4d9161eacb48bbc0a40cd9831"}, // pre-#875
	"git-and-shipping":     {"b53f775ad3ba195a450f71f00af9295620784d7accdedf1183b9f96229ae3aff"}, // pre-#875
	"kanban-and-memory":    {"a2b2f90ec2e19ace042ac1f4f07d15b2155c126bae8857b479fb3f89d4c538e3"}, // pre-#875
	"swarm-and-lings":      {"1b3257a7ea08d01e6b2ea05d0ab101b7d4cb3c1f0afececc97bf0f32e4b82a45"}, // pre-#875
	"guards":               {"9dc6132f0d2568c4fdfe384eb8af3bae7646a7957ec3df9c157de5d0b3b0a19c"}, // pre-#875
	"hive-getting-started": {"790bb073f0a82656266c13ed7dbd565c36343422acf6979c1593bf63bfeccd26"}, // cbaa9fc1
}

// knownShipped reports whether HASH is a body hive once shipped as NAME.
func knownShipped(name, hash string) bool {
	for _, h := range knownHashes[name] {
		if h == hash {
			return true
		}
	}
	return false
}
