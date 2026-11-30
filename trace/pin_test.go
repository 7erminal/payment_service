package trace

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
)

// Pinned provenance of the byte-identical copy of go-common/trace from
// 7erminal/msys_mobilization_gateway at commit
// a79a370ee178066e3f5a163ce69f0813cb6b249c (see README.md).
//
// This test fails if either pinned file is edited locally. To re-pin:
// replace the files wholesale from upstream and update these constants and
// README.md in the same commit.
const (
	pinnedSourceRepo   = "https://github.com/7erminal/msys_mobilization_gateway"
	pinnedSourceCommit = "a79a370ee178066e3f5a163ce69f0813cb6b249c"

	traceFile    = "trace.go"
	traceTestGo  = "trace_test.go"
	traceSHA256  = "f0b64d94455e6987b27c5128c297faa3d348881738c156b4d3668e417c19035b"
	traceBlobSHA = "c8725f302bd6676f9500202bb8d09f87b9657236"
	testSHA256   = "240d88110b538ee6ab755b580c8dad18a96086bfb6ba4977c21d58a2cfeb2433"
	testBlobSHA  = "a512aaf31faee39101ae21dfced6933a729d76a8"
)

// gitBlobSHA1 computes the git object id of the content, which is what the
// upstream repository reports for the pinned blob (verifiable via
// `git hash-object file` or the GitHub trees API).
func gitBlobSHA1(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestPinnedCopyIsUnmodified(t *testing.T) {
	cases := []struct {
		file    string
		sha256  string
		blobSHA string
	}{
		{traceFile, traceSHA256, traceBlobSHA},
		{traceTestGo, testSHA256, testBlobSHA},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			b, err := os.ReadFile(c.file)
			if err != nil {
				t.Fatalf("pinned file missing: %v", err)
			}
			if got := sha256Hex(b); got != c.sha256 {
				t.Fatalf("%s was modified: SHA-256 %s != pinned %s.\n"+
					"Do not edit the pinned copy locally; re-pin from %s @ %s.",
					c.file, got, c.sha256, pinnedSourceRepo, pinnedSourceCommit)
			}
			if got := gitBlobSHA1(b); got != c.blobSHA {
				t.Fatalf("%s was modified: git blob SHA %s != pinned %s", c.file, got, c.blobSHA)
			}
		})
	}
}
