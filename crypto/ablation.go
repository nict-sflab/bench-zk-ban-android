package crypto

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	abl "github.com/akakou/zk-ban-comparisons/ablation"
	"github.com/akakou/zk-ban/snark"
	"github.com/consensys/gnark-crypto/ecc/bls12-381/fr"
	"github.com/consensys/gnark/backend/groth16"
	blsGroth16 "github.com/consensys/gnark/backend/groth16/bls12-381"
	"github.com/consensys/gnark/backend/witness"
	"github.com/consensys/gnark/constraint"
	blsCS "github.com/consensys/gnark/constraint/bls12-381"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
	"linkg16"
)

var classicRevocationCounts = []int{6508}

type classicResult struct {
	Benchmark           string `json:"benchmark"`
	Operation           string `json:"operation"`
	Revocations         int    `json:"revocations"`
	EntriesPerProof     int    `json:"entries_per_proof"`
	ProofsPerOp         int    `json:"proofs_per_op"`
	MeasuredRevocations int    `json:"measured_revocations"`
	OmittedRevocations  int    `json:"omitted_revocations"`
	Constraints         int    `json:"constraints"`
	Scope               string `json:"scope"`
	Iterations          int    `json:"iterations"`
	Warmups             int    `json:"warmups"`
	NSPerOp             int64  `json:"ns_per_op"`
	Clock               string `json:"clock"`
	StartNS             int64  `json:"start_ns"`
	EndNS               int64  `json:"end_ns"`
	PID                 int    `json:"pid"`
	Workers             int    `json:"workers,omitempty"`
	NumCPU              int    `json:"num_cpu"`
	GOMAXPROCS          int    `json:"gomaxprocs"`
	GOOS                string `json:"goos"`
	GOARCH              string `json:"goarch"`
}

type classicProver struct {
	ccs     constraint.ConstraintSystem
	pk      groth16.ProvingKey
	w       witness.Witness
	shared  []fr.Element
	keys    []*blsGroth16.VerifyingKey
	known   [][]fr.Element
	workers int
}

func prepareClassic(revocations int) (*classicProver, error) {
	if revocations < 2*abl.RevocationsPerProof {
		return nil, fmt.Errorf("classic requires at least %d revocations", 2*abl.RevocationsPerProof)
	}
	ccs, err := frontend.Compile(snark.EcCurve.ScalarField(), r1cs.NewBuilder, &abl.SyncCircuit{})
	if err != nil {
		return nil, err
	}
	pk, vk, err := linkg16.Setup(ccs.(*blsCS.R1CS))
	if err != nil {
		return nil, err
	}
	var secret fr.Element
	if _, err := secret.SetRandom(); err != nil {
		return nil, err
	}
	secretInt := secret.BigInt(new(big.Int))
	assignment := &abl.SyncCircuit{SecretKey: secretInt}
	for i := range assignment.Entries {
		tag := big.NewInt(int64(i + 1))
		nym, err := snark.CommitHash(tag, secretInt)
		if err != nil {
			return nil, err
		}
		assignment.Entries[i] = abl.ClassicRevocationEntry{Tag: tag, Nym: new(big.Int).Add(nym, big.NewInt(1))}
	}
	w, err := frontend.NewWitness(assignment, snark.EcCurve.ScalarField())
	if err != nil {
		return nil, err
	}
	public, err := w.Public()
	if err != nil {
		return nil, err
	}
	// Match comparison-targets: floor division leaves the remainder unmeasured.
	proofCount := revocations / abl.RevocationsPerProof
	p := &classicProver{ccs: ccs, pk: pk, w: w, shared: []fr.Element{secret},
		keys: make([]*blsGroth16.VerifyingKey, proofCount), known: make([][]fr.Element, proofCount),
		workers: min(proofCount, min(8, max(1, runtime.GOMAXPROCS(0)/2)))}
	for i := range p.keys {
		p.keys[i] = vk
		p.known[i] = public.Vector().(fr.Vector)[1:]
	}
	return p, nil
}

func (p *classicProver) prove() ([]*blsGroth16.Proof, error) {
	proofs := make([]*blsGroth16.Proof, len(p.keys))
	errors := make([]error, len(proofs))
	var wg sync.WaitGroup
	for worker := 0; worker < p.workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := worker; i < len(proofs); i += p.workers {
				proof, err := groth16.Prove(p.ccs, p.pk, p.w)
				if err != nil {
					errors[i] = err
					return
				}
				proofs[i] = proof.(*blsGroth16.Proof)
			}
		}(worker)
	}
	wg.Wait()
	for _, err := range errors {
		if err != nil {
			return nil, err
		}
	}
	return proofs, nil
}

func benchmarkClassic(p *classicProver, revocations, iterations int, operation string) (classicResult, error) {
	result := classicResult{Operation: operation, Revocations: revocations,
		EntriesPerProof: abl.RevocationsPerProof, ProofsPerOp: len(p.keys),
		MeasuredRevocations: len(p.keys) * abl.RevocationsPerProof,
		OmittedRevocations:  revocations % abl.RevocationsPerProof,
		Constraints:         p.ccs.GetNbConstraints(), Iterations: iterations, Warmups: 1,
		Clock: "CLOCK_BOOTTIME", PID: os.Getpid(), NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
	if iterations <= 0 {
		return result, fmt.Errorf("iterations must be positive")
	}
	var proofs []*blsGroth16.Proof
	var linked *linkg16.Proof
	var measure func() error
	if operation == "sync" {
		result.Benchmark, result.Scope, result.Workers = "classic-sync-prove", "prove-preloaded", p.workers
		measure = func() error {
			var err error
			proofs, err = p.prove()
			return err
		}
	} else if operation == "auth" || operation == "verify" {
		// The reference auth/verify phases replicate one proof before timing.
		proof, err := groth16.Prove(p.ccs, p.pk, p.w)
		if err != nil {
			return result, err
		}
		proofs = make([]*blsGroth16.Proof, len(p.keys))
		for i := range proofs {
			proofs[i] = proof.(*blsGroth16.Proof)
		}
		linked, err = linkg16.Link(p.shared, proofs, p.keys, p.known)
		if err != nil {
			return result, err
		}
		if err := linkg16.Verify(linked, p.keys, p.known); err != nil {
			return result, err
		}
		if operation == "auth" {
			result.Benchmark, result.Scope = "classic-auth-link", "link-precomputed-proofs"
			measure = func() error {
				var err error
				linked, err = linkg16.Link(p.shared, proofs, p.keys, p.known)
				return err
			}
		} else {
			result.Benchmark, result.Scope = "classic-verify", "verify-linked-proof"
			measure = func() error { return linkg16.Verify(linked, p.keys, p.known) }
		}
	} else {
		return result, fmt.Errorf("unknown classic operation %q", operation)
	}
	timing := clientResult{Iterations: iterations}
	if err := measureClient(&timing, measure); err != nil {
		return result, err
	}
	result.StartNS, result.EndNS, result.NSPerOp = timing.StartNS, timing.EndNS, timing.NSPerOp
	if operation == "sync" {
		var err error
		linked, err = linkg16.Link(p.shared, proofs, p.keys, p.known)
		if err != nil {
			return result, err
		}
	}
	return result, linkg16.Verify(linked, p.keys, p.known)
}

func appendClassicResult(path, result string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(path, "ablation-results.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, result); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func runClassicBenchmarks(path string, report *benchmarkReport) {
	for _, count := range classicRevocationCounts {
		fmt.Fprintf(report.output, "classic revocations=%d entries_per_proof=%d phase=prepare\n", count, abl.RevocationsPerProof)
		p, err := prepareClassic(count)
		if err != nil {
			report.failure("classic-prepare", err)
			return
		}
		for _, operation := range []string{"sync", "auth", "verify"} {
			fmt.Fprintf(report.output, "classic operation=%s proofs=%d constraints=%d phase=measure\n", operation, len(p.keys), p.ccs.GetNbConstraints())
			result, err := benchmarkClassic(p, count, 5, operation)
			if err == nil {
				var encoded []byte
				encoded, err = json.Marshal(result)
				if err == nil {
					report.add(string(encoded), "")
					err = appendClassicResult(path, string(encoded))
				}
			}
			if err != nil {
				report.failure("classic-"+operation, err)
				return
			}
		}
	}
}
