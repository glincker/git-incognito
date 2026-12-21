# Changelog

## [0.12.0](https://github.com/glincker/git-incognito/compare/v0.11.0...v0.12.0) (2026-12-21)


### Features

* add --prune to guard baseline ([#96](https://github.com/glincker/git-incognito/issues/96)) ([348cba5](https://github.com/glincker/git-incognito/commit/348cba5478b4598b4562dac8186d76d087e7dae5)), refs [#84](https://github.com/glincker/git-incognito/issues/84)

## [0.11.0](https://github.com/glincker/git-incognito/compare/v0.10.0...v0.11.0) (2026-12-20)


### Features

* add dev container and more tool adapters, doctor checks, adopt --tools and adapter validation ([#88](https://github.com/glincker/git-incognito/issues/88)) ([f16ca62](https://github.com/glincker/git-incognito/commit/f16ca6281d3d4c759661f5d8fd6c1cde076505fb))
* add scan, an editor command, more adapters and hook manager support ([#90](https://github.com/glincker/git-incognito/issues/90)) ([1ebc339](https://github.com/glincker/git-incognito/commit/1ebc33915b046296561f95d01d348263d4673825))

## [0.10.0](https://github.com/glincker/git-incognito/compare/v0.9.1...v0.10.0) (2026-12-17)


### Features

* accept known guard findings with a baseline and logged inline allow markers ([caf3276](https://github.com/glincker/git-incognito/commit/caf3276cd0c99b7c324008cb6f306904d7f89147))
* agent hook adapters for Codex, Cursor and Gemini CLI with printable configs ([743b8dd](https://github.com/glincker/git-incognito/commit/743b8ddccad1fa741c5ac1086a0d0ab047c6b434))
* harden the MCP server with framed note text, a session read budget and a tool disable list ([e485601](https://github.com/glincker/git-incognito/commit/e4856014ae0b889343a2ec6f77b781408693eb1d))
* name the matched line ranges in guard fingerprint findings ([44f8195](https://github.com/glincker/git-incognito/commit/44f8195ca3cbe15f43e2f23f16f6d74f53e0ee9a))
* SARIF output for guard and ci check, and GitLab, Bitbucket and Azure CI templates ([bb8d536](https://github.com/glincker/git-incognito/commit/bb8d536b466eee3d9fbdc40a3518e952bbb13357))


### Bug Fixes

* address review of the guard, hook, MCP and CI changes ([07821b6](https://github.com/glincker/git-incognito/commit/07821b6c0b62aa21f2b238f84ee70c18b39fec46))


### Performance Improvements

* find matched line ranges only for reports that print them ([a238928](https://github.com/glincker/git-incognito/commit/a23892844106059f2c6981293f6c9b5b07c08ebe))

## [0.9.1](https://github.com/glincker/git-incognito/compare/v0.9.0...v0.9.1) (2026-12-17)


### Bug Fixes

* detect a dead sync owner on Windows so a crashed run does not block the next one ([#71](https://github.com/glincker/git-incognito/issues/71)) ([a4f0169](https://github.com/glincker/git-incognito/commit/a4f01694b353cd195705454c559fcf33e40b7e8e))

## [0.9.0](https://github.com/glincker/git-incognito/compare/v0.8.0...v0.9.0) (2026-12-17)


### Features

* publish the homebrew formula and scoop manifest with a tap deploy key ([44bbcb9](https://github.com/glincker/git-incognito/commit/44bbcb9e978cfba49f297991f6eb1f23137e66ff))

## [0.8.0](https://github.com/glincker/git-incognito/compare/v0.7.0...v0.8.0) (2026-12-16)


### Features

* add demo command, vhs tape and a clearer landing page ([efaa677](https://github.com/glincker/git-incognito/commit/efaa677f7378d36d472e8dbc33fe4ffe204e5a15))
* doctor --fix repairs index, hooks, excludes and stale journal or locks with backups ([ccc7d97](https://github.com/glincker/git-incognito/commit/ccc7d97b8909d5956937fca8f91f19be0ef7caa8))
* freeze go and node sdk contract with error type, cancellation, typed node api and apidiff workflow ([317c420](https://github.com/glincker/git-incognito/commit/317c42049a6fc9efd36b199743e814e37879c525))

## [0.7.0](https://github.com/glincker/git-incognito/compare/v0.6.0...v0.7.0) (2026-12-16)


### Features

* add on-disk format versions and a migrate command ([32e7dcd](https://github.com/glincker/git-incognito/commit/32e7dcde257f083c921b7027f93b7b8b34616f44))
* chain existing hooks, keep pre-push stdin and refuse tracked hooksPath ([c4c4bf4](https://github.com/glincker/git-incognito/commit/c4c4bf413a8169cb79164f2c86c039afa6eb1c9b))
* journal merges so a crash mid-merge is rolled back and redone ([47e3192](https://github.com/glincker/git-incognito/commit/47e319226b76a3cc6d0103e321dd230723b23b78))
* pin json output of remaining commands, exit code table and env var docs ([ea5dd20](https://github.com/glincker/git-incognito/commit/ea5dd2035e96df45121875aa3995606c8e3751e4))


### Bug Fixes

* format the ci backstop guard file ([8258033](https://github.com/glincker/git-incognito/commit/825803338662bfd0dddcad4b0361e55e050f3ca2))
* format the ci test file ([cf90eea](https://github.com/glincker/git-incognito/commit/cf90eead93c8db6599435366b9176dcbc36cb335))
* make windows tests and atomic replace solid, document failpoint env ([c5792f5](https://github.com/glincker/git-incognito/commit/c5792f546caeeb2d4fe6e4771ba868a733e2e9ec))

## [0.6.0](https://github.com/glincker/git-incognito/compare/v0.5.0...v0.6.0) (2026-12-16)


### Features

* add agent hook and snippet commands ([798c612](https://github.com/glincker/git-incognito/commit/798c612104e87dc0022fdf796de0ee52912a93b7))
* add github pages site with leak check playground ([f2f65ba](https://github.com/glincker/git-incognito/commit/f2f65baaa5faae9cbd9fd362e5ec1815ece099b0))
* add setup wizard that hides agent files and installs guards ([cd03456](https://github.com/glincker/git-incognito/commit/cd03456a13e202747f818adb5a678756a1cb00aa))
* add wasm entry for in-browser guard check ([1b1d4e4](https://github.com/glincker/git-incognito/commit/1b1d4e47a61edfcb8bd6a22fee9957e2cb763a66))
* winnowing fingerprints catch short excerpts of private notes ([e159978](https://github.com/glincker/git-incognito/commit/e159978940cabb2f4cc910e2bf882a86b13f456c))
* write a job summary from the action ci check ([d8c4d1f](https://github.com/glincker/git-incognito/commit/d8c4d1f5d02b2845e3e7660843a1667ac5b2cc7d))


### Bug Fixes

* harden guard with signal handling, an index refresh lock and a fail-closed streaming diff scan ([da898f5](https://github.com/glincker/git-incognito/commit/da898f55f3adfe8d98025701de2b5a690c841198))
* make paths and tests portable on windows, build git 2.42 with gnu99 ([397a125](https://github.com/glincker/git-incognito/commit/397a1257c4ded5bbed789c6b4e7504b9dbf4af56))

## [0.5.0](https://github.com/glincker/git-incognito/compare/v0.4.1...v0.5.0) (2026-12-16)


### Features

* add age-encrypted space core (seal, open, recipients) ([ccc829b](https://github.com/glincker/git-incognito/commit/ccc829bfdc2bde0d4eb07489549b753721988d64))
* add audit log, verify, export and record commands ([daab7bb](https://github.com/glincker/git-incognito/commit/daab7bb4b0ef804619cf4fe7e6afe38f0e575a8d))
* add ci init and ci check as a server-side guard backstop ([87abe86](https://github.com/glincker/git-incognito/commit/87abe860c4b7ea71595479d79deffa8693c49db9))
* add completion command and pin --json fields with golden tests ([3956ad9](https://github.com/glincker/git-incognito/commit/3956ad98412ddfccc84b8cda29e4942498df5976))
* add experimental public Go package pkg/incognito ([d6e4167](https://github.com/glincker/git-incognito/commit/d6e4167503500d352312d5ed863f94d4120d1a35))
* add fsx package with atomic writes and a cross-process file lock ([43edd57](https://github.com/glincker/git-incognito/commit/43edd57c333ed4bcdb810750520aee12d1465661))
* add git incognito space commands ([1572c21](https://github.com/glincker/git-incognito/commit/1572c21bcfc4589de6ca505e3db6707ce388b166))
* add hash-chained audit log package ([7328bc9](https://github.com/glincker/git-incognito/commit/7328bc901cae065ac08995de0117444f9a7b2905))
* add hooks snippet for lefthook, husky and pre-commit ([c7a26ca](https://github.com/glincker/git-incognito/commit/c7a26ca9d1563c27af4d4a68ff4e8a2de6152041))
* add Node wrapper for the npm package and SDK docs ([64b529f](https://github.com/glincker/git-incognito/commit/64b529f6fdc75ea0e4d0411eec9e479b4bfd2acc))
* add pre-commit hooks file and integrations guide ([f601fbf](https://github.com/glincker/git-incognito/commit/f601fbf4cfe67d2e43d38d047d9491feb19ff176))
* normalization v2 with NFKC, UTF-16 decoding and stale index detection ([3ebec88](https://github.com/glincker/git-incognito/commit/3ebec88bb6fb8fcc8c1ebd81bdfa63d5ed701469))
* run git with separate stderr, a scrubbed env, timeouts and streaming ([c6a48f6](https://github.com/glincker/git-incognito/commit/c6a48f6e1d20c0019790357238175754e16a6f66))


### Bug Fixes

* create the guard key under a lock so concurrent first runs agree ([4cfe383](https://github.com/glincker/git-incognito/commit/4cfe383b191afd8340ed61c4e7544a122ab165b2))
* restore the platform skip in the npm publish script ([0f624d6](https://github.com/glincker/git-incognito/commit/0f624d684296b9451740a4475695a4a72ef8829e))
* use the kernel file lock for the audit log on every platform ([4b356e3](https://github.com/glincker/git-incognito/commit/4b356e3cd721dfc1439cbb37429557d129943670))
* write registry, exclude, policy, receipt and manifest files atomically ([b7d8354](https://github.com/glincker/git-incognito/commit/b7d8354718aece5bc0c7d91b84f656b671467a22))

## [0.4.1](https://github.com/glincker/git-incognito/compare/v0.4.0...v0.4.1) (2026-12-16)


### Bug Fixes

* let the npm release skip a platform package that is not registered yet ([96f14a6](https://github.com/glincker/git-incognito/commit/96f14a6da7c4f5d3a55c17c89598f408a403b3f5))
* name the Windows x64 npm package git-incognito-windows-x64 ([53aea19](https://github.com/glincker/git-incognito/commit/53aea19dc87ef229251ab5c0cb8afd8dbec18783))
* warn when notes are too short to fingerprint ([68303bc](https://github.com/glincker/git-incognito/commit/68303bcb0e9321884e3fa0ec1ed94e28aa54cfda))

## [0.4.0](https://github.com/glincker/git-incognito/compare/v0.3.0...v0.4.0) (2026-12-16)


### Features

* add a leak guard benchmark ([be40733](https://github.com/glincker/git-incognito/commit/be40733fbed2f1c5b7112d9b051c961be6921993))
* add ai tool adapters for prompts, skills and rules ([07bc4c4](https://github.com/glincker/git-incognito/commit/07bc4c4b711013d2f6b4546fa77011781b31d904))
* add canary strings for private notes ([7c8f762](https://github.com/glincker/git-incognito/commit/7c8f762a30427171ec0a53a4a17c344444931b18))
* add context packs for agents ([a01ad13](https://github.com/glincker/git-incognito/commit/a01ad130a7f6a64c913b050987b1706e668e3596))
* add guard airlock and keyed fingerprint index ([fdd4f73](https://github.com/glincker/git-incognito/commit/fdd4f734018c9f7fbe3cc3ca482b3e41a3500fc8))
* add leak guard with content fingerprints ([7e2e5fc](https://github.com/glincker/git-incognito/commit/7e2e5fcbed4d82e3aea61d7b7174b0338c32b9c7))
* add mcp server for private notes ([18f7c1d](https://github.com/glincker/git-incognito/commit/18f7c1dfa72e39671dc6688ccebcec780336790c))
* add on and off visibility toggles and init scan ([9c0a118](https://github.com/glincker/git-incognito/commit/9c0a118271d9d5dc0cae6631bce819e455f766eb))
* add policy as code and one command onboarding ([b269596](https://github.com/glincker/git-incognito/commit/b269596197f3e8c7ee18b8f2b414f964cb870f3f))
* add signed leak receipts ([454a463](https://github.com/glincker/git-incognito/commit/454a46323949d45cf95ef35b0dfaf2a2ee7eb46c))
* detect agent files hiding each other ([bbc256c](https://github.com/glincker/git-incognito/commit/bbc256cdc1923dd7deead30e139c97f483aa5554))
* distribute binaries through npm with trusted publishing ([86eae65](https://github.com/glincker/git-incognito/commit/86eae65b7d35d8d9366048e3ae11fedd05823dfb))
* git-incognitor v0 engine ([d47c5ec](https://github.com/glincker/git-incognito/commit/d47c5ecacaf4f17eb52de5bb9ca138af26c6e294))
* link the private layer across git worktrees and monorepo folders ([64278dc](https://github.com/glincker/git-incognito/commit/64278dcde5e2d15f71ba8783748c9965d07e1d82))
* lint agent instruction and settings files ([3bcacce](https://github.com/glincker/git-incognito/commit/3bcacce557252cb8161144c6b2ce7d94aa26b571))
* normalize text before guard fingerprinting ([2a247e1](https://github.com/glincker/git-incognito/commit/2a247e17beadd88e9df19a910618f57d42be3a73))
* scan agent config files for secrets ([d8168b9](https://github.com/glincker/git-incognito/commit/d8168b99e157b6c0c0e71b2f1ea5cfd4c497848f))
* sync private notes across machines with safe merges ([7742abc](https://github.com/glincker/git-incognito/commit/7742abcc6fa4312d16cd60a28f87f8100cffee03))


### Bug Fixes

* give the sync merge a committer identity ([1b4c7c3](https://github.com/glincker/git-incognito/commit/1b4c7c362971a98d61ff580bf08b316217f0de84))
* make upgrade aware of npm installs ([c901e04](https://github.com/glincker/git-incognito/commit/c901e04f453126f4c96ffc333f76461d8adcbe6e))
* recognize the canary marker format in packs ([b630efa](https://github.com/glincker/git-incognito/commit/b630efafcdae24642e3681559d17f74e53c33de7))
* sign release checksums with a cosign bundle ([ba7453a](https://github.com/glincker/git-incognito/commit/ba7453ad84abc5e5307794c11712a2624e97c29b))
* strip color codes before the goreleaser deprecation check ([7c85dd8](https://github.com/glincker/git-incognito/commit/7c85dd88a3d6233f711c370039f283d56ffaa3e3))
* tag releases as plain vX.Y.Z ([#6](https://github.com/glincker/git-incognito/issues/6)) ([1b5082c](https://github.com/glincker/git-incognito/commit/1b5082caddc4487077d954793c07d0b2bbf66914))

## [0.3.0](https://github.com/glincker/git-incognito/compare/v0.2.0...v0.3.0) (2026-12-16)


### Features

* add a leak guard benchmark ([be40733](https://github.com/glincker/git-incognito/commit/be40733fbed2f1c5b7112d9b051c961be6921993))
* add ai tool adapters for prompts, skills and rules ([07bc4c4](https://github.com/glincker/git-incognito/commit/07bc4c4b711013d2f6b4546fa77011781b31d904))
* add canary strings for private notes ([7c8f762](https://github.com/glincker/git-incognito/commit/7c8f762a30427171ec0a53a4a17c344444931b18))
* add context packs for agents ([a01ad13](https://github.com/glincker/git-incognito/commit/a01ad130a7f6a64c913b050987b1706e668e3596))
* add guard airlock and keyed fingerprint index ([fdd4f73](https://github.com/glincker/git-incognito/commit/fdd4f734018c9f7fbe3cc3ca482b3e41a3500fc8))
* add leak guard with content fingerprints ([7e2e5fc](https://github.com/glincker/git-incognito/commit/7e2e5fcbed4d82e3aea61d7b7174b0338c32b9c7))
* add mcp server for private notes ([18f7c1d](https://github.com/glincker/git-incognito/commit/18f7c1dfa72e39671dc6688ccebcec780336790c))
* add on and off visibility toggles and init scan ([9c0a118](https://github.com/glincker/git-incognito/commit/9c0a118271d9d5dc0cae6631bce819e455f766eb))
* add policy as code and one command onboarding ([b269596](https://github.com/glincker/git-incognito/commit/b269596197f3e8c7ee18b8f2b414f964cb870f3f))
* add signed leak receipts ([454a463](https://github.com/glincker/git-incognito/commit/454a46323949d45cf95ef35b0dfaf2a2ee7eb46c))
* detect agent files hiding each other ([bbc256c](https://github.com/glincker/git-incognito/commit/bbc256cdc1923dd7deead30e139c97f483aa5554))
* distribute binaries through npm with trusted publishing ([86eae65](https://github.com/glincker/git-incognito/commit/86eae65b7d35d8d9366048e3ae11fedd05823dfb))
* git-incognitor v0 engine ([d47c5ec](https://github.com/glincker/git-incognito/commit/d47c5ecacaf4f17eb52de5bb9ca138af26c6e294))
* link the private layer across git worktrees and monorepo folders ([64278dc](https://github.com/glincker/git-incognito/commit/64278dcde5e2d15f71ba8783748c9965d07e1d82))
* lint agent instruction and settings files ([3bcacce](https://github.com/glincker/git-incognito/commit/3bcacce557252cb8161144c6b2ce7d94aa26b571))
* normalize text before guard fingerprinting ([2a247e1](https://github.com/glincker/git-incognito/commit/2a247e17beadd88e9df19a910618f57d42be3a73))
* scan agent config files for secrets ([d8168b9](https://github.com/glincker/git-incognito/commit/d8168b99e157b6c0c0e71b2f1ea5cfd4c497848f))
* sync private notes across machines with safe merges ([7742abc](https://github.com/glincker/git-incognito/commit/7742abcc6fa4312d16cd60a28f87f8100cffee03))


### Bug Fixes

* give the sync merge a committer identity ([1b4c7c3](https://github.com/glincker/git-incognito/commit/1b4c7c362971a98d61ff580bf08b316217f0de84))
* make upgrade aware of npm installs ([c901e04](https://github.com/glincker/git-incognito/commit/c901e04f453126f4c96ffc333f76461d8adcbe6e))
* recognize the canary marker format in packs ([b630efa](https://github.com/glincker/git-incognito/commit/b630efafcdae24642e3681559d17f74e53c33de7))
* strip color codes before the goreleaser deprecation check ([7c85dd8](https://github.com/glincker/git-incognito/commit/7c85dd88a3d6233f711c370039f283d56ffaa3e3))
* tag releases as plain vX.Y.Z ([#6](https://github.com/glincker/git-incognito/issues/6)) ([1b5082c](https://github.com/glincker/git-incognito/commit/1b5082caddc4487077d954793c07d0b2bbf66914))

## [0.2.0](https://github.com/glincker/git-incognito/compare/git-incognito-v0.1.0...git-incognito-v0.2.0) (2026-12-16)


### Features

* add ai tool adapters for prompts, skills and rules ([07bc4c4](https://github.com/glincker/git-incognito/commit/07bc4c4b711013d2f6b4546fa77011781b31d904))
* add leak guard with content fingerprints ([7e2e5fc](https://github.com/glincker/git-incognito/commit/7e2e5fcbed4d82e3aea61d7b7174b0338c32b9c7))
* add mcp server for private notes ([18f7c1d](https://github.com/glincker/git-incognito/commit/18f7c1dfa72e39671dc6688ccebcec780336790c))
* git-incognitor v0 engine ([d47c5ec](https://github.com/glincker/git-incognito/commit/d47c5ecacaf4f17eb52de5bb9ca138af26c6e294))


### Bug Fixes

* strip color codes before the goreleaser deprecation check ([7c85dd8](https://github.com/glincker/git-incognito/commit/7c85dd88a3d6233f711c370039f283d56ffaa3e3))
