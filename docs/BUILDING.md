# Building and provenance

Windows is the product platform. Run `scripts/build.ps1` with SDK 10.0.404, Go 1.27.4, Python 3.12 and NSIS 3.13 (amd64 Unicode). `global.json`, `go.mod`/`go.sum` and NuGet lockfiles pin inputs. The script restores locked packages, builds/tests, cross-publishes the native desktop payload and creates `artifacts/release`. A source ZIP must be built from a Git checkout (`git ls-files` defines its inventory); initialize/commit the extracted source when rebuilding from an archive. Do not use `-SkipTests` for acceptance.

The delivered 1.0.0 build was made on Linux with official Go/.NET downloads and Debian's NSIS 3.13-1 compiler/stubs. Recorded download digests are in `reference/toolchain-checksums.json` and `reference/nsis-build-inputs.json`. Build results are in `docs/evidence`. No binaries from the test-client harness or Linux fixture are included in the product.

The Linux NSIS compiler uses libc `tmpfile()`, which ignores TMPDIR and tries an unwritable system directory in this workspace. `scripts/nsis-tempdir.c` is a build-host-only adapter redirecting those temporary files into the explicitly writable TMPDIR using owner-only, immediately unlinked files. It does not change the Windows stub or disable any sandbox restriction. It is not needed on Windows and is not linked into the product.

```sh
cc -shared -fPIC -O2 -Wall -Wextra -Werror -o /absolute/build/nsis-tmpdir.so scripts/nsis-tempdir.c
TMPDIR=/absolute/writable/temp \
LD_PRELOAD=/absolute/build/nsis-tmpdir.so \
NSISDIR=/absolute/nsis/share/nsis \
python3 scripts/package.py --nsis /absolute/nsis/bin/makensis
```

`scripts/generate-notices.py` regenerates notices/SBOM from restored local caches and the NSIS copyright file. It performs no downloads. Review the pinned MODULES table whenever dependencies change; runtime subcomponent notices are retained verbatim. `docs/upstream-patches` records the two modified server dependencies. Test/optional client packages are marked excluded in the SBOM and are not shipped as executable product dependencies.

The source may receive evidence/documentation-only commits after executable compilation. `docs/evidence/build-provenance.json` records the code commit for the final executables. Artifact hashes bind the delivered files. Deterministic compiler flags do not imply a proven byte-identical full installer rebuild.

The source ZIP includes `source-files.txt`, so packaging works without Git history. Build provenance and current test evidence are in `docs/evidence/v1.0.0/`. The version is 1.0.0; native Windows operation remains an explicit assumption, not a passed runtime test.

For the long protocol matrix, build `engine/cmd/jetfxp-sftp-probe` with `-tags testfixture`, set `JETFXP_LARGE_GIB=5` and `JETFXP_SFTP_PROBE` to its absolute path, then run `tests/protocol_integration.py` against the test host. Use `JETFXP_LONG_TESTS=1` for the 31-second bandwidth test. Test executables are excluded from packages.
