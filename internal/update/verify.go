package update

import (
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// A new version is only put in place with a proof that GitHub's own machines
// built it from this repository, in the release run, for the tag of that
// version. The run signs with a key that lives for minutes and is certified for
// that run alone, so there is no signing key that anyone could lose, and
// whoever can replace the files of a release still cannot make the proof.
// Checking it needs no network: the roots of trust are below.
//
// They are Sigstore's public ones, from its npm package @sigstore/tuf. When
// Sigstore changes them, put the new file here before the next release.
//
//go:embed trusted_root.json
var trustedRoot []byte

const (
	repository = "https://github.com/Gsxcheng/axonport"
	workflows  = repository + "/.github/workflows/"
	issuer     = "https://token.actions.githubusercontent.com"
	provenance = "https://slsa.dev/provenance/"
)

func refOf(version string) string { return "refs/tags/v" + version }

// CheckFiles is for the release run: it looks at a release the way programs
// that are out there will, before anyone can download it.
func CheckFiles(dir, ref string, names ...string) error {
	proof, err := os.ReadFile(filepath.Join(dir, ProofFile))
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := prove(proof, sum(filepath.Join(dir, n)), ref); err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
	}
	return nil
}

// prove checks that proof covers a file with this SHA-256, built from ref.
func prove(proof []byte, sum, ref string) error { return Prove(proof, sum, "release.yml", ref) }

// Prove checks that a workflow of our repository made a file with this
// SHA-256, running for ref.
func Prove(proof []byte, sum, workflow, ref string) error {
	digest, err := hex.DecodeString(sum)
	if err != nil || len(digest) != 32 {
		return errors.New("not a SHA-256")
	}
	tr, err := root.NewTrustedRootFromJSON(trustedRoot)
	if err != nil {
		return err
	}
	var b bundle.Bundle
	if err := b.UnmarshalJSON(proof); err != nil {
		return err
	}
	v, err := verify.NewVerifier(tr, verify.WithSignedCertificateTimestamps(1), verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1))
	if err != nil {
		return err
	}
	san, err := verify.NewSANMatcher(workflows+workflow+"@"+ref, "")
	if err != nil {
		return err
	}
	iss, err := verify.NewIssuerMatcher(issuer, "")
	if err != nil {
		return err
	}
	id, err := verify.NewCertificateIdentity(san, iss, certificate.Extensions{
		SourceRepositoryURI: repository, SourceRepositoryRef: ref, RunnerEnvironment: "github-hosted"})
	if err != nil {
		return err
	}
	res, err := v.Verify(&b, verify.NewPolicy(verify.WithArtifactDigest("sha256", digest), verify.WithCertificateIdentity(id)))
	if err != nil {
		return err
	}
	if res.Statement == nil || !strings.HasPrefix(res.Statement.PredicateType, provenance) {
		return errors.New("this proof is not about how the file was built")
	}
	return nil
}
