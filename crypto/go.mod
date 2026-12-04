module github.com/akakou/benchzkban/crypto

go 1.26.8

replace github.com/akakou/zk-ban-system => ../../zk-ban-system

replace github.com/akakou/zk-ban-android => ../../zk-ban-android/crypto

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
	github.com/akakou/zk-ban-android v0.0.0-00010101000000-000000000000
	github.com/akakou/zk-ban-comparisons/ablation v0.0.0-00010101000000-000000000000
	github.com/consensys/gnark v0.16.5
	github.com/consensys/gnark-crypto v0.22.1-0.20261109214502-1b28c4e97311
	golang.org/x/mobile v0.0.0-20260908204917-8b95e45f8d3e
	golang.org/x/sys v0.49.0
	linkg16 v0.0.0
)

require (
	ariga.io/atlas v0.31.1-0.20250212144724-069be8033e83 // indirect
	entgo.io/ent v0.14.4 // indirect
	github.com/agext/levenshtein v1.2.1 // indirect
	github.com/akakou/zk-ban-system v0.0.0-00010101000000-000000000000 // indirect
	github.com/apparentlymart/go-textseg/v13 v13.0.0 // indirect
	github.com/apparentlymart/go-textseg/v15 v15.0.0 // indirect
	github.com/bits-and-blooms/bitset v1.25.0 // indirect
	github.com/blang/semver/v4 v4.0.0 // indirect
	github.com/bmatcuk/doublestar v1.3.4 // indirect
	github.com/cockroachdb/errors v1.12.0 // indirect
	github.com/cockroachdb/logtags v0.0.0-20230118201751-21c54148d20b // indirect
	github.com/cockroachdb/redact v1.1.5 // indirect
	github.com/fxamacker/cbor/v2 v2.9.2 // indirect
	github.com/getsentry/sentry-go v0.27.0 // indirect
	github.com/go-openapi/inflect v0.19.0 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/pprof v0.0.0-20260802141513-ef3492d7dac3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/hcl/v2 v2.13.0 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/labstack/echo/v4 v4.13.3 // indirect
	github.com/labstack/gommon v0.4.2 // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-sqlite3 v1.14.28 // indirect
	github.com/mitchellh/go-wordwrap v0.0.0-20150314170334-ad45545899c7 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/rogpeppe/go-internal v1.13.1 // indirect
	github.com/ronanh/intcomp v1.1.1 // indirect
	github.com/rs/zerolog v1.35.1 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	github.com/valyala/fasttemplate v1.2.2 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/zclconf/go-cty v1.14.4 // indirect
	github.com/zclconf/go-cty-yaml v1.1.0 // indirect
	golang.org/x/crypto v0.58.0 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/net v0.61.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
)
