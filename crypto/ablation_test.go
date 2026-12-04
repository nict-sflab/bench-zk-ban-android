package crypto

import (
	"testing"

	abl "github.com/akakou/zk-ban-comparisons/ablation"
	"github.com/consensys/gnark-crypto/ecc/bls12-381/fr"
	"linkg16"
)

func TestClassicLinkedPhases(t *testing.T) {
	count := 2*abl.RevocationsPerProof + 1
	p, err := prepareClassic(count)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"sync", "auth", "verify"} {
		t.Run(operation, func(t *testing.T) {
			result, err := benchmarkClassic(p, count, 1, operation)
			if err != nil {
				t.Fatal(err)
			}
			if result.ProofsPerOp != 2 || result.EntriesPerProof != abl.RevocationsPerProof ||
				result.MeasuredRevocations != count-1 || result.OmittedRevocations != 1 {
				t.Fatalf("does not match reference floor-division coverage: %+v", result)
			}
			if result.EndNS <= result.StartNS || result.NSPerOp != result.EndNS-result.StartNS || result.Warmups != 1 {
				t.Fatalf("invalid phase timing: %+v", result)
			}
		})
	}
	// A linked proof must remain bound to every advertised public input.
	proofs, err := p.prove()
	if err != nil {
		t.Fatal(err)
	}
	linked, err := linkg16.Link(p.shared, proofs, p.keys, p.known)
	if err != nil {
		t.Fatal(err)
	}
	if err := linkg16.Verify(linked, p.keys, p.known); err != nil {
		t.Fatal(err)
	}
	known := append([][]fr.Element(nil), p.known...)
	known[0] = append([]fr.Element(nil), known[0]...)
	one := fr.One()
	known[0][0].Add(&known[0][0], &one)
	if err := linkg16.Verify(linked, p.keys, known); err == nil {
		t.Fatal("accepted a linked proof after changing a revocation entry")
	}
}
