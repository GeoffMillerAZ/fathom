# LX-70b · A3 widened native preflight

LX-70b A3 native preflight verdict: SUPPLY PASSED

The widened F118 cohort supplied 584 gradeable file/provider-package
importing pairs against the fixed floor of 300. This native-only stage supplied
the baseline for the separately run [A3 holdout](lx-70b-go-exposure-holdout.md).

| Subject | Gradeable pairs | Completed arms | Failed arms | Erroneous loaded roots |
| --- | ---: | ---: | ---: | ---: |
| gopass, reused | 65 | 5 | 0 | 0 |
| sqlc, reused | 4 | 5 | 0 | 0 |
| syft, new | 440 | 5 | 0 | 2 |
| kwok, new | 75 | 5 | 0 | 0 |
| **Pooled** | **584** | **20** | **0** | **2** |

The initial [69-pair preflight](lx-70b-go-exposure-native-preflight.md)
supplied ten unchanged arms. The operator added ten arms on the two new
subjects using the same F111 serialized race oracle, with tests loaded, cgo
off, workspace mode off and readonly offline module resolution after setup.
The two syft error diagnostics were counted per arm and excluded from usable
native truth.

Go 1.26.0 rejected the syft module's Go version before fetching. A Go 1.27.4
cache fetch was interrupted, and the exact Go 1.26.8 toolchain later completed
syft's setup. Kwok's setup completed on Go 1.26.0. Neither unsuccessful
attempt ran a native arm or the product.

The F121-R5 guard checked effective module, build and GOPATH cache locations
outside all four source checkouts and checked each new arm before dispatch.
The ten historical arms predate the guard and were reused by exact digest.

The [A3 public source manifest](../../../../calibration/oracles/lang-library/lx70b-holdout/_reference/testdata/f126-a3-public/PUBLIC-SHA256.txt)
binds the widened instrument.
