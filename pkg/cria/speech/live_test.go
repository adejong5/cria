// Cria: Built on Vikunja.
// Copyright 2026-present Cria contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package speech_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/cria/speech"

	"github.com/stretchr/testify/require"
)

// The variables a test against a real speech-to-text server goes by.
const (
	liveURL   = "CRIA_SPEECH_LIVE_URL"
	liveModel = "CRIA_SPEECH_LIVE_MODEL"
	// A folder of clips. Next to each clip is a file of the same name
	// ending in .txt: what is said in it. Numbers are best written in
	// figures there ("at 3", "the 15th"), as speech models write them.
	liveClips = "CRIA_SPEECH_LIVE_CLIPS"
	// Optional: names the speech model is told beforehand, as the lists of
	// who speaks are, with commas between them. Run with and without to
	// see what they change.
	liveNames = "CRIA_SPEECH_LIVE_NAMES"
)

// The kinds of clip the folder may hold.
var liveKinds = map[string]string{
	".webm": "audio/webm",
	".ogg":  "audio/ogg",
	".m4a":  "audio/mp4",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".flac": "audio/flac",
}

var notWords = regexp.MustCompile(`[^\p{L}\p{N}\s]+`)

// words is what was said without what a writer adds to it: capitals,
// commas, full stops.
func words(said string) []string {
	return strings.Fields(strings.ToLower(notWords.ReplaceAllString(said, "")))
}

// TestLiveClips is the test set a speech model is chosen by: your own clips,
// as your household says tasks into its own microphones, and how many of
// their words the model heard. It runs by hand, never in CI, and no clip is
// kept in the repository: a voice is a person's own.
//
//	CRIA_SPEECH_LIVE_URL=http://127.0.0.1:8000 CRIA_SPEECH_LIVE_MODEL=<model> CRIA_SPEECH_LIVE_CLIPS=<folder> go test ./pkg/cria/speech/ -run Live -v
func TestLiveClips(t *testing.T) {
	base, model, folder := os.Getenv(liveURL), os.Getenv(liveModel), os.Getenv(liveClips)
	if base == "" || model == "" || folder == "" {
		t.Skipf("no real speech server: set %s, %s and %s to run this", liveURL, liveModel, liveClips)
	}
	t.Cleanup(speech.StandIn(base, model, nil))
	// Nothing outside the folder is read, whatever its files are named.
	root, err := os.OpenRoot(folder)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	found, err := os.ReadDir(folder)
	require.NoError(t, err)

	var names func() []string
	if told := os.Getenv(liveNames); told != "" {
		names = func() []string { return strings.Split(told, ",") }
	}
	var heard, all, whole, clips int
	var took time.Duration
	for _, each := range found {
		kind := liveKinds[strings.ToLower(filepath.Ext(each.Name()))]
		if each.IsDir() || kind == "" {
			continue
		}
		said, err := root.ReadFile(strings.TrimSuffix(each.Name(), filepath.Ext(each.Name())) + ".txt")
		if err != nil {
			t.Logf("SKIPPED %s: nothing says what is said in it", each.Name())
			continue
		}
		clip, err := root.Open(each.Name())
		require.NoError(t, err)
		start := time.Now()
		// One clip at a time, each as another person: the speech server
		// has a processor to share.
		text, err := speech.TranscribeWith(context.Background(), int64(clips+1), clip, kind, names)
		spent := time.Since(start)
		_ = clip.Close()
		require.NoError(t, err, each.Name())

		got := map[string]int{}
		for _, word := range words(text) {
			got[word]++
		}
		wanted, right := words(string(said)), 0
		for _, word := range wanted {
			if got[word] > 0 {
				got[word]--
				right++
			}
		}
		clips++
		took += spent
		heard += right
		all += len(wanted)
		if right == len(wanted) {
			whole++
		} else {
			t.Logf("WRONG %s: said %q, heard %q", each.Name(), strings.TrimSpace(string(said)), text)
		}
		t.Logf("%s: %d of %d words in %s", each.Name(), right, len(wanted), spent.Round(100*time.Millisecond))
	}
	require.NotZero(t, clips, "no clip with its words in %s", folder)
	t.Logf("SCORE %s with %s: %d of %d words heard, %d of %d clips whole, %s a clip", t.Name(), model, heard, all, whole, clips, (took / time.Duration(clips)).Round(100*time.Millisecond))
}
