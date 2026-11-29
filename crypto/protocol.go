package crypto

import (
	"fmt"
	"runtime"
	"slices"

	zkban "github.com/akakou/zk-ban"
	"github.com/akakou/zk-ban/bench"
	"github.com/akakou/zk-ban/circuit"
	"github.com/akakou/zk-ban/core"
	"github.com/akakou/zk-ban/precomputes"
	"github.com/akakou/zk-ban/snark"
	"github.com/akakou/zk-ban/test"
	"github.com/consensys/gnark/backend/groth16"
)

type clientProvers struct {
	params       test.TestParams
	k            int
	sync         *snark.SyncParams
	auth, update *snark.SnarkParams
}

func benchmarkClient(client *clientProvers, setting bench.Setting, operation string) (clientResult, error) {
	result := newClientResult(setting, operation)
	if operation != "sync" && operation != "auth" && operation != "update" {
		return result, fmt.Errorf("unknown operation %q", operation)
	}
	previousT, previousK := core.MaxPeriod, core.MaxSession
	defer func() { core.MaxPeriod, core.MaxSession = previousT, previousK }()
	core.MaxPeriod, core.MaxSession = setting.T, setting.K
	if client.params.GPK == nil {
		client.params = test.PrepareParams()
	}
	params := &client.params
	rl, err := params.GSK.GenerateRL(test.EmptyRevocationList(), test.EmptyRevokedNyms(setting.NymCount), 1)
	if err != nil {
		return result, err
	}
	if operation == "auth" {
		authRL := test.EmptyRevocationList()
		for i := range authRL.Entries {
			authRL.Entries[i].Period.SetInt64(rl.Entries[len(rl.Entries)-1].Period.Int64() + int64(i) + 1)
		}
		authRL, err = params.GSK.GenerateRL(authRL, test.EmptyRevokedNyms(setting.NymCount), 1)
		if err != nil {
			return result, err
		}
		rl.Entries = slices.Concat(rl.Entries, authRL.Entries)
		result.MeasuredNyms *= 2
	}
	result.MeasuredPeriods = len(rl.Entries)
	if client.sync == nil || client.k != setting.K {
		base, err := snark.InitSNARK(circuit.NewSyncCircuit(params.GPK))
		if err != nil {
			return result, err
		}
		client.sync, err = snark.NewSyncParams(base)
		if err != nil {
			return result, err
		}
		client.k, client.auth, client.update = setting.K, nil, nil
	}
	prover := client.sync
	if operation == "sync" {
		result.Workers = min(len(rl.Entries), min(8, max(1, runtime.GOMAXPROCS(0)/2)))
		result.Constraints = prover.ConstraintSystem.GetNbConstraints()
		err := measureClient(&result, func() ([]*zkban.SyncProof, error) {
			return zkban.SyncProves(params.USK, rl, prover)
		}, func(proofs []*zkban.SyncProof) error {
			for i, proof := range proofs {
				wit, err := circuit.NewSyncWitness(params.USK, rl.Entries[i])
				if err != nil {
					return err
				}
				public, err := wit.Public()
				if err != nil {
					return err
				}
				if err := groth16.Verify(proof.Proof, prover.VerifyKey.Groth16, public); err != nil {
					return err
				}
				result.VerifiedProofs++
			}
			return nil
		})
		return result, err
	}

	// Auth and Update consume Sync proofs prepared before measurement.
	syncProofs, err := zkban.SyncProves(params.USK, rl, prover)
	if err != nil {
		return result, err
	}
	signer := params.Signer()
	if operation == "auth" {
		if client.auth == nil {
			client.auth, err = snark.InitSNARK(&precomputes.AuthCircuit{})
			if err != nil {
				return result, err
			}
		}
		auth := client.auth
		result.Constraints = auth.ConstraintSystem.GetNbConstraints()
		authProver := auth.Prover()
		err = measureClient(&result, func() (*zkban.Signature, error) {
			return zkban.Sign(params.M, params.CNT, signer, params.GPK, authProver, syncProofs, prover.VerifyKey)
		}, func(signature *zkban.Signature) error {
			if err := signature.Verify(params.M, params.Period, rl, params.GPK, auth.VerifyKey, prover.VerifyKey); err != nil {
				return err
			}
			result.VerifiedSignatures++
			return nil
		})
		return result, err
	}
	if client.update == nil {
		client.update, err = snark.InitSNARK(&precomputes.UpdateCircuit{})
		if err != nil {
			return result, err
		}
	}
	update := client.update
	result.Constraints = update.ConstraintSystem.GetNbConstraints()
	updateProver := update.Prover()
	err = measureClient(&result, func() (*zkban.UpdateRequest, error) {
		return zkban.RequestUpdate(params.NextPeriod, signer, params.GPK, updateProver, syncProofs, prover.VerifyKey)
	}, func(request *zkban.UpdateRequest) error {
		if err := request.Verify(params.NextPeriod, params.Period, rl, params.GPK, update.VerifyKey, prover.VerifyKey); err != nil {
			return err
		}
		result.VerifiedRequests++
		return nil
	})
	return result, err
}
