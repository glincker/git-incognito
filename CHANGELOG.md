# Changelog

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
