module github.com/akakou/benchzkban/crypto

go 1.26.8

replace github.com/akakou/zk-ban-system => ../../zk-ban-system

replace github.com/akakou/zk-ban => ../../zk-ban

replace github.com/akakou/gnark-precomputes => ../../gnark-precomputes

replace github.com/akakou/gnark-serializable => ../../gnark-serializable

replace github.com/akakou/zk-ban-system/dump => ../../zk-ban-system/dump

replace github.com/akakou/zk-ban-comparisons/ablation => ../../zk-ban-comparison-targets/ablation

replace linkg16 => ../../linkg16

// gnark's optional Solidity tool is not used by the Android benchmark.
exclude github.com/consensys/gnark-solidity-checker v0.2.0

require (
	github.com/akakou/zk-ban v0.0.0-00010101000000-000000000000
	github.com/akakou/zk-ban-comparisons/ablation v0.0.0-00010101000000-000000000000
	github.com/consensys/gnark v0.16.5
	golang.org/x/mobile v0.0.0-20260908204917-8b95e45f8d3e
	golang.org/x/sys v0.49.0
)

require (
	github.com/bits-and-blooms/bitset v1.25.0 // indirect
	github.com/blang/semver/v4 v4.0.0 // indirect
	github.com/consensys/gnark-crypto v0.22.1-0.20261109214502-1b28c4e97311 // indirect
	github.com/fxamacker/cbor/v2 v2.9.2 // indirect
	github.com/google/pprof v0.0.0-20260802141513-ef3492d7dac3 // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ronanh/intcomp v1.1.1 // indirect
	github.com/rs/zerolog v1.35.1 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	linkg16 v0.0.0 // indirect
)
