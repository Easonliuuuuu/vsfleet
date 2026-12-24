# Changelog

## Unreleased

### Features

* **tui:** chart a vApp in its workspace by adding up its member VMs: summed CPU against the vApp's CPU limit and summed active memory, plus each member's peak CPU, ready and limited time, with `s` to sort busiest first; members are read in batches under vCenter's 64-metric query limit
* **assessment:** capture vApps as their own `vapp` collection (inventory schema 20) with their CPU/memory allocation, status colours and startup order, and list them on `vRP` after the resource pools as RVTools does; `vapp show` and the TUI vApp workspace show the allocation and startup order ([#276](https://github.com/Easonliuuuuu/vsfleet/issues/276))
* **assessment:** add `assessment metadata`, a fixed-schema export of stored tags and custom attributes, `assessment metadata-report` for saved TOML report definitions with membership comparison (`--base`), and an opt-in `vsfleetMetadata` export sheet handled by the sharing profiles ([#217](https://github.com/Easonliuuuuu/vsfleet/issues/217))
* **assessment:** collect bounded, opt-in VM performance history (`assessment perf`) with a conservative sizing signal, stored apart from inventory runs and shown in `assessment report` and a `vsfleetPerformance` export sheet ([#214](https://github.com/Easonliuuuuu/vsfleet/issues/214))
* **assessment:** attribute datastore growth and project free-space thresholds
* **health:** add an absolute datastore free-space floor

### Bug Fixes

* **tui:** keep a chart title's statistics at widths where they fit with one column to spare; the title used to drop them altogether
* **assessment:** count metadata coverage over every object in a collection instead of the first one, so a partial tag failure is reported as `partial`; report metadata sources as `denied`, `unsupported` or `not_recorded` instead of folding them into `unavailable` ([#217](https://github.com/Easonliuuuuu/vsfleet/issues/217))
* **assessment:** make `assessment perf collect -o json` exit non-zero when collection fails for every context, matching the text output
* **assessment:** stop reporting a clean orphan scan when datastore browse evidence is missing ([#115](https://github.com/Easonliuuuuu/vsfleet/issues/115))
* **vsphere:** make tag lookups honor the context's TLS policy and transport, so `--tls thumbprint` no longer fails the tagging endpoint against a private-CA certificate ([#190](https://github.com/Easonliuuuuu/vsfleet/issues/190))
* **vsphere:** pass the connection test with the built-in ReadOnly role instead of requiring `Sessions.ValidateSession` ([#189](https://github.com/Easonliuuuuu/vsfleet/issues/189))
* **decommission:** rename the clean verdict from `ready` to `no-blockers` so it never reads as authorization to delete ([#98](https://github.com/Easonliuuuuu/vsfleet/issues/98))

## [0.7.3](https://github.com/Easonliuuuuu/vsfleet/compare/v0.7.2...v0.7.3) (2026-12-24)


### Features

* **assessment:** export a Markdown health and drift digest ([#647](https://github.com/Easonliuuuuu/vsfleet/issues/647)) ([923c896](https://github.com/Easonliuuuuu/vsfleet/commit/923c8962311bca21a88d9aa031ebc88a9d463360))
* **other:** remove expired CLI compatibility shims ([#614](https://github.com/Easonliuuuuu/vsfleet/issues/614)) ([b467f48](https://github.com/Easonliuuuuu/vsfleet/commit/b467f48a7053a4f95c315428ccde60d7cd2cc090))
* **tui:** add a vCenter capacity dashboard ([#654](https://github.com/Easonliuuuuu/vsfleet/issues/654)) ([9c4e256](https://github.com/Easonliuuuuu/vsfleet/commit/9c4e256e6df0fe516c2de83e1bc73d0869893fa9))
* **tui:** add performance trends to the cluster workspace ([#657](https://github.com/Easonliuuuuu/vsfleet/issues/657)) ([050203d](https://github.com/Easonliuuuuu/vsfleet/commit/050203d07b1083d01affdbeb35328682a92381a1))
* **tui:** align performance charts across resource views ([#668](https://github.com/Easonliuuuuu/vsfleet/issues/668)) ([df56319](https://github.com/Easonliuuuuu/vsfleet/commit/df5631945bc80bb3626876534cac1d973d174fa9))
* **tui:** audit resource growth from the capacity dashboard ([#661](https://github.com/Easonliuuuuu/vsfleet/issues/661)) ([9bb7416](https://github.com/Easonliuuuuu/vsfleet/commit/9bb741656dde8723da34192ff8ee41a65237a466))
* **tui:** chart vCenter CPU and memory history ([#655](https://github.com/Easonliuuuuu/vsfleet/issues/655)) ([cc3eb19](https://github.com/Easonliuuuuu/vsfleet/commit/cc3eb192af8963d576d42d28da6f9bf043d6524f))
* **tui:** compare cluster performance on the vCenter dashboard ([#656](https://github.com/Easonliuuuuu/vsfleet/issues/656)) ([6583a9f](https://github.com/Easonliuuuuu/vsfleet/commit/6583a9fac64b6886f6b9bf1caa0af3af6e313e41))
* **tui:** draw VM and vApp charts as line panels on large terminals ([#678](https://github.com/Easonliuuuuu/vsfleet/issues/678)) ([1a30f5f](https://github.com/Easonliuuuuu/vsfleet/commit/1a30f5f3f25555a0c75b3b75297145ceee92fb40))
* **tui:** move cluster performance comparison to the Clusters tab ([#670](https://github.com/Easonliuuuuu/vsfleet/issues/670)) ([542b60a](https://github.com/Easonliuuuuu/vsfleet/commit/542b60adffaa4ab02c1cfe925c0e2f9ab03f0f73))
* **tui:** move the Capacity page into Trends ([#676](https://github.com/Easonliuuuuu/vsfleet/issues/676)) ([0188f53](https://github.com/Easonliuuuuu/vsfleet/commit/0188f53d58b863909419064e70e0f62d43bd9d5b))
* **tui:** move Trends, Changes, Health and Captures into the Dashboard ([#684](https://github.com/Easonliuuuuu/vsfleet/issues/684)) ([b3eb2ed](https://github.com/Easonliuuuuu/vsfleet/commit/b3eb2ed408805d9d41ce44100fdcc11611a66911))
* **tui:** open the dashboard on vCenter alarms and what needs attention ([#673](https://github.com/Easonliuuuuu/vsfleet/issues/673)) ([7a5baf3](https://github.com/Easonliuuuuu/vsfleet/commit/7a5baf35c9fb2874b720d466cc961defff11c325))
* **tui:** separate operational history from migration readiness ([#662](https://github.com/Easonliuuuuu/vsfleet/issues/662)) ([d28655a](https://github.com/Easonliuuuuu/vsfleet/commit/d28655acf67eb7920d7cbfec5c5d4c0083df46a6))
* **tui:** show capture history and forecasts on the capacity dashboard ([#658](https://github.com/Easonliuuuuu/vsfleet/issues/658)) ([b3cffeb](https://github.com/Easonliuuuuu/vsfleet/commit/b3cffeb241bcc9c87e569717ed5f0cfb8ba494c2))
* **tui:** show each vCenter's last capture and clean up old ones ([#686](https://github.com/Easonliuuuuu/vsfleet/issues/686)) ([818687c](https://github.com/Easonliuuuuu/vsfleet/commit/818687cbb5f6a40bda9ad44800c1e3e6de5fec49))
* **tui:** show utilization and allocation panels on the dashboard ([#667](https://github.com/Easonliuuuuu/vsfleet/issues/667)) ([a025be3](https://github.com/Easonliuuuuu/vsfleet/commit/a025be309834f1460b9ba74e0e725dd30c1aff7f))
* **tui:** summarize findings and recent changes on the dashboard ([#659](https://github.com/Easonliuuuuu/vsfleet/issues/659)) ([b5b51cb](https://github.com/Easonliuuuuu/vsfleet/commit/b5b51cb5e2a7dfc1eff2cb0a7f270724ebbc9a9f))


### Bug Fixes

* **assessment:** keep each vCenter's latest capture when pruning ([#681](https://github.com/Easonliuuuuu/vsfleet/issues/681)) ([3e32fb1](https://github.com/Easonliuuuuu/vsfleet/commit/3e32fb1334889c3c5eeab990eb0d138c341e0476))
* **tui:** add up each vCenter's own captures in Trends ([#682](https://github.com/Easonliuuuuu/vsfleet/issues/682)) ([1d1db52](https://github.com/Easonliuuuuu/vsfleet/commit/1d1db527d847d6ea39c918ef01190d696905f4a8))
* **tui:** clarify dashboard navigation and cluster comparisons ([#669](https://github.com/Easonliuuuuu/vsfleet/issues/669)) ([095cf7b](https://github.com/Easonliuuuuu/vsfleet/commit/095cf7b5b7a6af0d9b10d92a07f14588ba1ed31c))
* **tui:** correct dashboard VM counts and show sample coverage ([#665](https://github.com/Easonliuuuuu/vsfleet/issues/665)) ([6dc0cf9](https://github.com/Easonliuuuuu/vsfleet/commit/6dc0cf9a7aed6edff56abce551e7de242f61856c))
* **tui:** keep valid vCenter trends when another site fails ([#660](https://github.com/Easonliuuuuu/vsfleet/issues/660)) ([112370d](https://github.com/Easonliuuuuu/vsfleet/commit/112370ddea00d30803418a2d13ace0b453c85766))
* **tui:** keep vsfleet open when Ctrl-C cancels an SSH session ([#685](https://github.com/Easonliuuuuu/vsfleet/issues/685)) ([b409893](https://github.com/Easonliuuuuu/vsfleet/commit/b40989362abd31e50ae7a4e1c0d8656eb1299559))
* **tui:** open findings and changes from the Overview with Enter ([#675](https://github.com/Easonliuuuuu/vsfleet/issues/675)) ([a4ff026](https://github.com/Easonliuuuuu/vsfleet/commit/a4ff026b0a3a6c4ccbe33e6d149773c11975adf9))
* **tui:** scope History health to the selected vCenter ([#653](https://github.com/Easonliuuuuu/vsfleet/issues/653)) ([fbf6ef0](https://github.com/Easonliuuuuu/vsfleet/commit/fbf6ef0f708dce8025d3aad3e98e5c07fca3882f))
* **vsphere:** keep alarm names when one definition is missing ([#672](https://github.com/Easonliuuuuu/vsfleet/issues/672)) ([e1b7261](https://github.com/Easonliuuuuu/vsfleet/commit/e1b7261060d7bdde78a9924ab5f87cf2494f1e86))

## [0.7.2](https://github.com/Easonliuuuuu/vsfleet/compare/v0.7.1...v0.7.2) (2026-12-16)


### Features

* **assessment:** export printable HTML reports with light and dark themes ([#644](https://github.com/Easonliuuuuu/vsfleet/issues/644)) ([e8b87fb](https://github.com/Easonliuuuuu/vsfleet/commit/e8b87fb953053cdc117f3d33c1888de72a03cccf))


### Bug Fixes

* **assessment:** keep a cancelled capture's results and finish the run ([#630](https://github.com/Easonliuuuuu/vsfleet/issues/630)) ([be83ce0](https://github.com/Easonliuuuuu/vsfleet/commit/be83ce01a419dac4100e927292938db69d8b73e3)), closes [#617](https://github.com/Easonliuuuuu/vsfleet/issues/617)
* **vsphere:** log out of a login that lands after its session was forgotten ([#637](https://github.com/Easonliuuuuu/vsfleet/issues/637)) ([0ff279a](https://github.com/Easonliuuuuu/vsfleet/commit/0ff279a0625a64c07ef8ddad412b03b0b64f6bdf))
* **vsphere:** share one login between concurrent connects to a context ([#631](https://github.com/Easonliuuuuu/vsfleet/issues/631)) ([fad7224](https://github.com/Easonliuuuuu/vsfleet/commit/fad7224a3af1e1d19369f5316c446a38533d2671)), closes [#616](https://github.com/Easonliuuuuu/vsfleet/issues/616)

## [0.7.1](https://github.com/Easonliuuuuu/vsfleet/compare/v0.7.0...v0.7.1) (2026-11-23)


### Features

* **tui:** add vsfleet update to check for and install a new release ([#615](https://github.com/Easonliuuuuu/vsfleet/issues/615)) ([1c6aac9](https://github.com/Easonliuuuuu/vsfleet/commit/1c6aac9fa58d3f5cb59ae723f34eac73855fd640))


### Bug Fixes

* **release:** replace winget distribution with scoop ([#612](https://github.com/Easonliuuuuu/vsfleet/issues/612)) ([e0af3d4](https://github.com/Easonliuuuuu/vsfleet/commit/e0af3d48f83d381a8ab2a387aa781f6548815de2))

## [0.7.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.6.3...v0.7.0) (2026-11-09)


### ⚠ BREAKING CHANGES

* **compatibility:** list left-out RVTools columns and rename vRP to match ([#603](https://github.com/Easonliuuuuu/vsfleet/issues/603))
* **compatibility:** export the vSwitch, vPort, dvSwitch and dvPort policy columns ([#601](https://github.com/Easonliuuuuu/vsfleet/issues/601))
* **compatibility:** export the vDatastore configuration and RVTools' vMultiPath layout ([#600](https://github.com/Easonliuuuuu/vsfleet/issues/600))
* **compatibility:** export each VM's cluster rules and HA settings ([#599](https://github.com/Easonliuuuuu/vsfleet/issues/599))
* **compatibility:** export the vCPU, vMemory, vTools, vUSB, vNetwork, vDisk and vSnapshot configuration columns ([#597](https://github.com/Easonliuuuuu/vsfleet/issues/597))
* **compatibility:** export SRM Placeholder, the Tools-reported OS and vCD/vUSB Device Node and Type ([#596](https://github.com/Easonliuuuuu/vsfleet/issues/596))
* **compatibility:** export the vHost, vNIC, vHBA and vSC_VMK configuration columns ([#585](https://github.com/Easonliuuuuu/vsfleet/issues/585))
* **compatibility:** export the remaining vInfo identity, boot and hardware columns ([#584](https://github.com/Easonliuuuuu/vsfleet/issues/584))
* **tui:** run plain ssh and leave users, keys and routes to ~/.ssh/config ([#581](https://github.com/Easonliuuuuu/vsfleet/issues/581))
* **other:** add export and db, rename --history-db to --db, remove the assessment group ([#516](https://github.com/Easonliuuuuu/vsfleet/issues/516))
* **other:** move capture lifecycle under capture ([#514](https://github.com/Easonliuuuuu/vsfleet/issues/514))
* **other:** move stored analysis under analyze ([#513](https://github.com/Easonliuuuuu/vsfleet/issues/513))
* **other:** read captures with --run in get and describe ([#512](https://github.com/Easonliuuuuu/vsfleet/issues/512))
* **other:** `get` no longer takes `--where` or `--wide`; use `--field-selector`, `-l CATEGORY=NAME` and `-o wide`.
* **other:** `<kind> list`, `<kind> show`, `vm events`, `status`, `compatibility report` and `assessment perf show` are removed, as is `-f/--filter`; see the table above.
* **config:** replace context commands with kubectl config verbs, -n and -A ([#505](https://github.com/Easonliuuuuu/vsfleet/issues/505))
* **other:** add kinds registry and api-resources ([#504](https://github.com/Easonliuuuuu/vsfleet/issues/504))
* **compatibility:** match RVTools Tools status semantics ([#463](https://github.com/Easonliuuuuu/vsfleet/issues/463))
* **vsphere:** collect host hardware, time and certificate details ([#460](https://github.com/Easonliuuuuu/vsfleet/issues/460))
* **compatibility:** RVTools-profile exports write Folder as /<datacenter>/<path> (empty for a VM inside a vApp) and VI SDK Server as host[:port] without the URL scheme. Pipelines that match vsfleet's previous forms must update.

### Features

* **assessment:** flag clusters short of HA failover capacity ([#594](https://github.com/Easonliuuuuu/vsfleet/issues/594)) ([e661cfe](https://github.com/Easonliuuuuu/vsfleet/commit/e661cfe74bd7403df1122fe9dc015a4acaeadf38))
* **assessment:** flag datastores provisioned beyond their capacity ([#595](https://github.com/Easonliuuuuu/vsfleet/issues/595)) ([9326f24](https://github.com/Easonliuuuuu/vsfleet/commit/9326f24cb8b99a58e52a393f210790f04712e983))
* **assessment:** use mem.usage for active memory when mem.active is not kept ([#464](https://github.com/Easonliuuuuu/vsfleet/issues/464)) ([0e40804](https://github.com/Easonliuuuuu/vsfleet/commit/0e408042e70cc141a86487f9e675d2da3981f8aa))
* **assessment:** warn on datastores below 15% free, critical below 10% ([#605](https://github.com/Easonliuuuuu/vsfleet/issues/605)) ([fbb2ee2](https://github.com/Easonliuuuuu/vsfleet/commit/fbb2ee22328974f620bb78f3042aba2a630f2bb3))
* **compatibility:** export # NICs and # HBAs to vHost ([#462](https://github.com/Easonliuuuuu/vsfleet/issues/462)) ([e448576](https://github.com/Easonliuuuuu/vsfleet/commit/e44857614afac250d86c7a592141264d9fc4b5bf)), closes [#461](https://github.com/Easonliuuuuu/vsfleet/issues/461)
* **compatibility:** export captured VM, cluster and datastore columns ([#459](https://github.com/Easonliuuuuu/vsfleet/issues/459)) ([19dd110](https://github.com/Easonliuuuuu/vsfleet/commit/19dd110320e074e28b2054be9d1c990838ca911e))
* **compatibility:** export each VM's cluster rules and HA settings ([#599](https://github.com/Easonliuuuuu/vsfleet/issues/599)) ([c424b8e](https://github.com/Easonliuuuuu/vsfleet/commit/c424b8ed423f62a2cf36c1cfbe3f56315583a16a))
* **compatibility:** export SRM Placeholder, the Tools-reported OS and vCD/vUSB Device Node and Type ([#596](https://github.com/Easonliuuuuu/vsfleet/issues/596)) ([5828c3c](https://github.com/Easonliuuuuu/vsfleet/commit/5828c3c30ee1090c831faf01d5ca2ae453a601af))
* **compatibility:** export the remaining vInfo identity, boot and hardware columns ([#584](https://github.com/Easonliuuuuu/vsfleet/issues/584)) ([62b29b4](https://github.com/Easonliuuuuu/vsfleet/commit/62b29b4149c8dffa46ea6a4e74591042d2a4e943))
* **compatibility:** export the vCPU, vMemory, vTools, vUSB, vNetwork, vDisk and vSnapshot configuration columns ([#597](https://github.com/Easonliuuuuu/vsfleet/issues/597)) ([a594440](https://github.com/Easonliuuuuu/vsfleet/commit/a5944404bc561f8cdc504d62698fcaef3d6ee37f))
* **compatibility:** export the vDatastore configuration and RVTools' vMultiPath layout ([#600](https://github.com/Easonliuuuuu/vsfleet/issues/600)) ([4a6d696](https://github.com/Easonliuuuuu/vsfleet/commit/4a6d6965fef54f8c954fa96599b1f9fde7822cae))
* **compatibility:** export the vHost, vNIC, vHBA and vSC_VMK configuration columns ([#585](https://github.com/Easonliuuuuu/vsfleet/issues/585)) ([3a119b4](https://github.com/Easonliuuuuu/vsfleet/commit/3a119b44a10b684382fb6006985f771b49ef2ee0))
* **compatibility:** export the vSwitch, vPort, dvSwitch and dvPort policy columns ([#601](https://github.com/Easonliuuuuu/vsfleet/issues/601)) ([83721b4](https://github.com/Easonliuuuuu/vsfleet/commit/83721b4267aea2ba80e486cc46071529aeb3d660))
* **compatibility:** export vInfo storage and file location columns ([#583](https://github.com/Easonliuuuuu/vsfleet/issues/583)) ([f8ecf97](https://github.com/Easonliuuuuu/vsfleet/commit/f8ecf9729281de67e6cfc6a614700edef7408805))
* **compatibility:** list left-out RVTools columns and rename vRP to match ([#603](https://github.com/Easonliuuuuu/vsfleet/issues/603)) ([fa66866](https://github.com/Easonliuuuuu/vsfleet/commit/fa668669b77ee6ad417f7832716b434ad8cebb0a))
* **compatibility:** match RVTools folder, server and vInfo columns ([#446](https://github.com/Easonliuuuuu/vsfleet/issues/446)) ([f09d6a3](https://github.com/Easonliuuuuu/vsfleet/commit/f09d6a3fb938cf534554f02359df4df54652c2b5))
* **config:** replace context commands with kubectl config verbs, -n and -A ([#505](https://github.com/Easonliuuuuu/vsfleet/issues/505)) ([cff061a](https://github.com/Easonliuuuuu/vsfleet/commit/cff061aaa9fd01230ebe72daccb220d2d4d4c693)), closes [#498](https://github.com/Easonliuuuuu/vsfleet/issues/498)
* **other:** add export and db, rename --history-db to --db, remove the assessment group ([#516](https://github.com/Easonliuuuuu/vsfleet/issues/516)) ([5ecf442](https://github.com/Easonliuuuuu/vsfleet/commit/5ecf442940a6e23ec01c0d299ad8e228145034ac))
* **other:** add kinds registry and api-resources ([#504](https://github.com/Easonliuuuuu/vsfleet/issues/504)) ([07095fe](https://github.com/Easonliuuuuu/vsfleet/commit/07095fe411fed910708b772a1f04aa3f44a7e7eb))
* **other:** add kubectl output and selector flags to get ([#507](https://github.com/Easonliuuuuu/vsfleet/issues/507)) ([077d5b6](https://github.com/Easonliuuuuu/vsfleet/commit/077d5b6394570f194906ee0ee1cee1abb981945c)), closes [#501](https://github.com/Easonliuuuuu/vsfleet/issues/501)
* **other:** add kubectl verbs get, describe, events, top, explain and cluster-info ([#506](https://github.com/Easonliuuuuu/vsfleet/issues/506)) ([6efce4c](https://github.com/Easonliuuuuu/vsfleet/commit/6efce4cf7154332f284d7c9df56a0f94a0a1c516)), closes [#500](https://github.com/Easonliuuuuu/vsfleet/issues/500)
* **other:** move capture lifecycle under capture ([#514](https://github.com/Easonliuuuuu/vsfleet/issues/514)) ([69f8c6e](https://github.com/Easonliuuuuu/vsfleet/commit/69f8c6e02991b24a264d44fe8bd95ff47ce3b131))
* **other:** move stored analysis under analyze ([#513](https://github.com/Easonliuuuuu/vsfleet/issues/513)) ([15ef99f](https://github.com/Easonliuuuuu/vsfleet/commit/15ef99f57c37a5302d7ff78ecbb59a4b9ff6e3bf))
* **other:** read captures with --run in get and describe ([#512](https://github.com/Easonliuuuuu/vsfleet/issues/512)) ([4928ff4](https://github.com/Easonliuuuuu/vsfleet/commit/4928ff491a25430d1677144749451a2f3421129d))
* **tui:** add Health vCenter column, finding detail and filter ([#487](https://github.com/Easonliuuuuu/vsfleet/issues/487)) ([4a06c3a](https://github.com/Easonliuuuuu/vsfleet/commit/4a06c3a1d75a1a56aea93b078a438ca631dd0e34))
* **tui:** detail the selected run and compare from the Runs pane ([#486](https://github.com/Easonliuuuuu/vsfleet/issues/486)) ([ccd5394](https://github.com/Easonliuuuuu/vsfleet/commit/ccd53948f074db1a20d24f90474384fb96fefa53))
* **tui:** explain History pane marks and columns in help ([#465](https://github.com/Easonliuuuuu/vsfleet/issues/465)) ([68b6d58](https://github.com/Easonliuuuuu/vsfleet/commit/68b6d582b15f4a037fee19d448cface38d72c092))
* **tui:** label Changes scope, scroll its inspector, fit short screens ([#484](https://github.com/Easonliuuuuu/vsfleet/issues/484)) ([c9c6ed7](https://github.com/Easonliuuuuu/vsfleet/commit/c9c6ed77660eabeae503a5e0ef46ecd8f676b845))
* **tui:** run plain ssh and leave users, keys and routes to ~/.ssh/config ([#581](https://github.com/Easonliuuuuu/vsfleet/issues/581)) ([1503065](https://github.com/Easonliuuuuu/vsfleet/commit/15030656056cbb3f31bf2077be1af9be73047c11))
* **tui:** show every address of the VM you open ([#582](https://github.com/Easonliuuuuu/vsfleet/issues/582)) ([3064e14](https://github.com/Easonliuuuuu/vsfleet/commit/3064e1422038524888172c1f94ac1426ed6c4847))
* **tui:** show what's new after an upgrade and before one ([#610](https://github.com/Easonliuuuuu/vsfleet/issues/610)) ([797cbb1](https://github.com/Easonliuuuuu/vsfleet/commit/797cbb19cb4a7fac90207fe7d50351bc9017193f))
* **tui:** sort each tab by its columns from a sort menu ([#588](https://github.com/Easonliuuuuu/vsfleet/issues/588)) ([2bee73f](https://github.com/Easonliuuuuu/vsfleet/commit/2bee73ff3fb9b0c7c6ad5aecb41b10d51b145960))
* **vsphere:** collect cluster HA, DRS and DPM settings for vCluster ([#457](https://github.com/Easonliuuuuu/vsfleet/issues/457)) ([97090f6](https://github.com/Easonliuuuuu/vsfleet/commit/97090f6b576af67e31fd6818ee4246bfbf8d222f))
* **vsphere:** collect host hardware, time and certificate details ([#460](https://github.com/Easonliuuuuu/vsfleet/issues/460)) ([500f971](https://github.com/Easonliuuuuu/vsfleet/commit/500f971e07795cf8acf917e7e0aee0adc49d2d27))
* **vsphere:** collect Storage DRS space thresholds for datastore clusters ([#608](https://github.com/Easonliuuuuu/vsfleet/issues/608)) ([e48cfad](https://github.com/Easonliuuuuu/vsfleet/commit/e48cfad548b1f2455dda8022d72d2e64b80d040a))
* **vsphere:** collect triggered alarms on datastores ([#606](https://github.com/Easonliuuuuu/vsfleet/issues/606)) ([c903f54](https://github.com/Easonliuuuuu/vsfleet/commit/c903f549a54832613c0a170bd09387fb2029eabe))
* **vsphere:** collect VM hardware version and export it to vInfo ([#444](https://github.com/Easonliuuuuu/vsfleet/issues/444)) ([dd4dd9a](https://github.com/Easonliuuuuu/vsfleet/commit/dd4dd9a3ec9584ed15f755b6fa99f5b551b6aaa3))
* **vsphere:** collect vSAN capacity reserves and count enforced ones as used ([#609](https://github.com/Easonliuuuuu/vsfleet/issues/609)) ([d3eb6cf](https://github.com/Easonliuuuuu/vsfleet/commit/d3eb6cf7303d5c9eef48c9ccc8ece44828473a8d))


### Bug Fixes

* **assessment:** allow restore into empty history without --force ([#497](https://github.com/Easonliuuuuu/vsfleet/issues/497)) ([803cab9](https://github.com/Easonliuuuuu/vsfleet/commit/803cab9d96628a557c1df2295f4435b3f8daefb0))
* **assessment:** compare a VM once per vCenter in capture diff ([#557](https://github.com/Easonliuuuuu/vsfleet/issues/557)) ([3a8eb2d](https://github.com/Easonliuuuuu/vsfleet/commit/3a8eb2d3c706b3c18dc5f36cd02a887fbc7cbe56))
* **assessment:** compare an RVTools import only on fields it recorded ([#559](https://github.com/Easonliuuuuu/vsfleet/issues/559)) ([362eaf9](https://github.com/Easonliuuuuu/vsfleet/commit/362eaf921ff253d9ef323943a0a6134fabbcd99e))
* **assessment:** honour -o json in assessment delete ([#494](https://github.com/Easonliuuuuu/vsfleet/issues/494)) ([a53dcff](https://github.com/Easonliuuuuu/vsfleet/commit/a53dcfff3a55eb51a02bcd1e4e95606e984a25e9)), closes [#493](https://github.com/Easonliuuuuu/vsfleet/issues/493)
* **assessment:** include vApp changes in assessment diff ([#449](https://github.com/Easonliuuuuu/vsfleet/issues/449)) ([42d645f](https://github.com/Easonliuuuuu/vsfleet/commit/42d645fa6aef1ae19b2c2c835355cb97ea094dce))
* **assessment:** judge datastore overcommitment only from captures that record it ([#598](https://github.com/Easonliuuuuu/vsfleet/issues/598)) ([1648d16](https://github.com/Easonliuuuuu/vsfleet/commit/1648d16961f553f0e91c4cfe0af37be6523cde82))
* **assessment:** judge decommission on the VM's own references ([#537](https://github.com/Easonliuuuuu/vsfleet/issues/537)) ([0bdb5d4](https://github.com/Easonliuuuuu/vsfleet/commit/0bdb5d4500efa73b2c13f3c3055881548b34886f)), closes [#527](https://github.com/Easonliuuuuu/vsfleet/issues/527)
* **assessment:** keep RVTools imports out of live VM history and diffs ([#534](https://github.com/Easonliuuuuu/vsfleet/issues/534)) ([332a4cb](https://github.com/Easonliuuuuu/vsfleet/commit/332a4cb230167c413dc51c49f65ff307aaf5704f))
* **assessment:** key a LUN by its canonical name in captures before schema 35 ([#604](https://github.com/Easonliuuuuu/vsfleet/issues/604)) ([3c78ab5](https://github.com/Easonliuuuuu/vsfleet/commit/3c78ab55397af3001c19f3a54e961901346d5da3))
* **assessment:** make analyze output say what to do and when ([#536](https://github.com/Easonliuuuuu/vsfleet/issues/536)) ([55d78c9](https://github.com/Easonliuuuuu/vsfleet/commit/55d78c9f6ce00396101eeec83c78a7567846d5c2)), closes [#524](https://github.com/Easonliuuuuu/vsfleet/issues/524)
* **assessment:** match imported snapshots by name and creation time ([#558](https://github.com/Easonliuuuuu/vsfleet/issues/558)) ([0f72117](https://github.com/Easonliuuuuu/vsfleet/commit/0f72117c9a3232ce45f5c262a5f0c8d5f6e9a886))
* **assessment:** name a registered rule in the health help example ([#447](https://github.com/Easonliuuuuu/vsfleet/issues/447)) ([1a3a175](https://github.com/Easonliuuuuu/vsfleet/commit/1a3a17543efd3436759d6d47c969d0ba81e2f5a4))
* **assessment:** name history snapshots and warn on import time zones ([#538](https://github.com/Easonliuuuuu/vsfleet/issues/538)) ([d6f3c92](https://github.com/Easonliuuuuu/vsfleet/commit/d6f3c92d2c8657796261eda2375cb8e8f68a37fd)), closes [#523](https://github.com/Easonliuuuuu/vsfleet/issues/523)
* **assessment:** order same-named topology subjects by their identity ([#448](https://github.com/Easonliuuuuu/vsfleet/issues/448)) ([c2600cd](https://github.com/Easonliuuuuu/vsfleet/commit/c2600cdab16eb4e21424c8649e14ee9464123caf))
* **assessment:** place describe capture's performance window against the capture ([#561](https://github.com/Easonliuuuuu/vsfleet/issues/561)) ([2db50bc](https://github.com/Easonliuuuuu/vsfleet/commit/2db50bc580791a9788b048adea75f096c8076d99))
* **assessment:** scope --run latest and VM history to selected contexts ([#530](https://github.com/Easonliuuuuu/vsfleet/issues/530)) ([d1c9b10](https://github.com/Easonliuuuuu/vsfleet/commit/d1c9b100d369ad7583a2c35a7f0b5b63ceca3c53)), closes [#522](https://github.com/Easonliuuuuu/vsfleet/issues/522) [#525](https://github.com/Easonliuuuuu/vsfleet/issues/525)
* **assessment:** scope capture diff and describe capture to contexts ([#542](https://github.com/Easonliuuuuu/vsfleet/issues/542)) ([acc5935](https://github.com/Easonliuuuuu/vsfleet/commit/acc59359a977efa33d2db67ff9b7f6988561cc94))
* **assessment:** treat a VM whose host is hidden as having unknown cluster rules ([#611](https://github.com/Easonliuuuuu/vsfleet/issues/611)) ([8136710](https://github.com/Easonliuuuuu/vsfleet/commit/81367105f10d4eba558190e6a3917a3ef13feefb))
* **compatibility:** derive Tools verdicts from RVTools Tools status ([#515](https://github.com/Easonliuuuuu/vsfleet/issues/515)) ([648b89a](https://github.com/Easonliuuuuu/vsfleet/commit/648b89a1072f0a48478d849716766677eff7bcac))
* **compatibility:** match RVTools Tools status semantics ([#463](https://github.com/Easonliuuuuu/vsfleet/issues/463)) ([a38c3f2](https://github.com/Easonliuuuuu/vsfleet/commit/a38c3f28b888b6c5aae663949a0142a90ea932b4))
* **compatibility:** match RVTools vDisk header names ([#456](https://github.com/Easonliuuuuu/vsfleet/issues/456)) ([f46defc](https://github.com/Easonliuuuuu/vsfleet/commit/f46defc3d3bb5c725f4f2e43315d81a87c990c23))
* **compatibility:** read RVTools Max MTU and derive host threads and uplink port groups ([#517](https://github.com/Easonliuuuuu/vsfleet/issues/517)) ([9882207](https://github.com/Easonliuuuuu/vsfleet/commit/9882207ad78a6316e10697fb1185b41943535651)), closes [#491](https://github.com/Easonliuuuuu/vsfleet/issues/491)
* **compatibility:** read thousands-formatted numbers in RVTools imports ([#458](https://github.com/Easonliuuuuu/vsfleet/issues/458)) ([4f9dd7c](https://github.com/Easonliuuuuu/vsfleet/commit/4f9dd7cb3f720837d4a317d088d8aa5b883337ef))
* **compatibility:** stop explain rvtools claiming VI SDK Server keeps the scheme ([#578](https://github.com/Easonliuuuuu/vsfleet/issues/578)) ([9f67bb8](https://github.com/Easonliuuuuu/vsfleet/commit/9f67bb80b7894d0b4720dbbf7c9b5bbad66a7f8c))
* **config:** stop suggesting the administrator account for new contexts ([#579](https://github.com/Easonliuuuuu/vsfleet/issues/579)) ([28351ab](https://github.com/Easonliuuuuu/vsfleet/commit/28351ab245b7702fb366b76fd1c669eff3998e79))
* **other:** polish CLI output found by the lab sweep ([#529](https://github.com/Easonliuuuuu/vsfleet/issues/529)) ([6539f19](https://github.com/Easonliuuuuu/vsfleet/commit/6539f19c73a0bec9a057a226c071dc6e1682334e))
* **other:** reject a split "! =" in --where expressions ([#485](https://github.com/Easonliuuuuu/vsfleet/issues/485)) ([cad7a9a](https://github.com/Easonliuuuuu/vsfleet/commit/cad7a9ae2e8248dcd62c80598e9f2b75871be1d7))
* **other:** replace stale CLI command references ([#539](https://github.com/Easonliuuuuu/vsfleet/issues/539)) ([99daf29](https://github.com/Easonliuuuuu/vsfleet/commit/99daf299b060190496f4fd9e2161ef4b2c65ad59))
* **other:** say capture in CLI output and help ([#543](https://github.com/Easonliuuuuu/vsfleet/issues/543)) ([f70228d](https://github.com/Easonliuuuuu/vsfleet/commit/f70228d81ca5e30f7fe160df0a42985dd89be4b8))
* **release:** build with patched Go and gate on vulnerabilities ([#569](https://github.com/Easonliuuuuu/vsfleet/issues/569)) ([b21a9c7](https://github.com/Easonliuuuuu/vsfleet/commit/b21a9c7de092b6a4afed8dda695d50eb16b731f8))
* **tui:** class resizes as sizing and keep History spans forward ([#481](https://github.com/Easonliuuuuu/vsfleet/issues/481)) ([811f09d](https://github.com/Easonliuuuuu/vsfleet/commit/811f09ddf9d1ba67a5aa46d1d4b1d50b9769c114)), closes [#470](https://github.com/Easonliuuuuu/vsfleet/issues/470) [#471](https://github.com/Easonliuuuuu/vsfleet/issues/471)
* **tui:** keep History hub scrolling, coverage and capture refusals in place ([#480](https://github.com/Easonliuuuuu/vsfleet/issues/480)) ([7b9897e](https://github.com/Easonliuuuuu/vsfleet/commit/7b9897eb16c01486e699bf4ff77d70be1bd8b032)), closes [#466](https://github.com/Easonliuuuuu/vsfleet/issues/466) [#467](https://github.com/Easonliuuuuu/vsfleet/issues/467) [#468](https://github.com/Easonliuuuuu/vsfleet/issues/468) [#469](https://github.com/Easonliuuuuu/vsfleet/issues/469)
* **tui:** keep pinned runs in line and refuse run edits in the demo ([#483](https://github.com/Easonliuuuuu/vsfleet/issues/483)) ([fd81890](https://github.com/Easonliuuuuu/vsfleet/commit/fd81890a88325c1a1692b44b1945cc72c1d9e6dd)), closes [#474](https://github.com/Easonliuuuuu/vsfleet/issues/474)
* **tui:** show History fields in operator names and record vanished VMs ([#482](https://github.com/Easonliuuuuu/vsfleet/issues/482)) ([4ccd778](https://github.com/Easonliuuuuu/vsfleet/commit/4ccd778eed69d03f0096e31254340aedeaf4a891)), closes [#472](https://github.com/Easonliuuuuu/vsfleet/issues/472) [#473](https://github.com/Easonliuuuuu/vsfleet/issues/473)
* **tui:** unify detail sizes and give the demo complete history ([#488](https://github.com/Easonliuuuuu/vsfleet/issues/488)) ([80cdad1](https://github.com/Easonliuuuuu/vsfleet/commit/80cdad10824afac358e57e3f8ac5bc60d3105954))
* **vsphere:** name the distributed switch of pNIC uplinks ([#531](https://github.com/Easonliuuuuu/vsfleet/issues/531)) ([c8e36f9](https://github.com/Easonliuuuuu/vsfleet/commit/c8e36f9004f8f7249c36b690b63bce3eaba5b9dd)), closes [#526](https://github.com/Easonliuuuuu/vsfleet/issues/526)
* **vsphere:** report permission-hidden hosts on get ([#535](https://github.com/Easonliuuuuu/vsfleet/issues/535)) ([cbcf291](https://github.com/Easonliuuuuu/vsfleet/commit/cbcf2913a616f779d77fb7a651f682fe9404905f)), closes [#533](https://github.com/Easonliuuuuu/vsfleet/issues/533)
* **vsphere:** report permission-hidden networks on get ([#532](https://github.com/Easonliuuuuu/vsfleet/issues/532)) ([159c7ac](https://github.com/Easonliuuuuu/vsfleet/commit/159c7ac4d770048a307e35081e3dea9dd1fb5d6f)), closes [#528](https://github.com/Easonliuuuuu/vsfleet/issues/528)

## [0.6.3](https://github.com/Easonliuuuuu/vsfleet/compare/v0.6.2...v0.6.3) (2026-10-12)


### Features

* **tui:** animate demo startup and preview connection setup ([#384](https://github.com/Easonliuuuuu/vsfleet/issues/384)) ([cadd634](https://github.com/Easonliuuuuu/vsfleet/commit/cadd634ca0e71f9d7a9e6b93e8e4e08d078cec0d))
* **tui:** browse VMs and templates by folder ([#411](https://github.com/Easonliuuuuu/vsfleet/issues/411)) ([2321476](https://github.com/Easonliuuuuu/vsfleet/commit/2321476027558e49a6468f138467fb5081b2dabb))
* **tui:** lead the Trends pane with what needs attention ([#429](https://github.com/Easonliuuuuu/vsfleet/issues/429)) ([5ba54fa](https://github.com/Easonliuuuuu/vsfleet/commit/5ba54fa0aad6b208a062fb88212be9470c9b1960))
* **tui:** show live vCenter events beside stored changes in the VM timeline ([#365](https://github.com/Easonliuuuuu/vsfleet/issues/365)) ([0dbdd6b](https://github.com/Easonliuuuuu/vsfleet/commit/0dbdd6b35acc24ad521adb3b0b4e4827dc85bdcb))


### Bug Fixes

* **assessment:** name the enabled frame policies in port group findings ([#409](https://github.com/Easonliuuuuu/vsfleet/issues/409)) ([0b9f6f1](https://github.com/Easonliuuuuu/vsfleet/commit/0b9f6f19da808cb25785197427a29ffa79bec4e6))
* **assessment:** report a deleted port group as a dangling reference ([#407](https://github.com/Easonliuuuuu/vsfleet/issues/407)) ([d0afe26](https://github.com/Easonliuuuuu/vsfleet/commit/d0afe2640e38062f60606b6b1c6e07ee48546309))
* **assessment:** scope missing VM configuration to the VMs that lack it ([#408](https://github.com/Easonliuuuuu/vsfleet/issues/408)) ([2f01e00](https://github.com/Easonliuuuuu/vsfleet/commit/2f01e000e3d384fc998df6a813d84a95a7df570a))
* **assessment:** treat fields a restricted account cannot see as unknown, not moved ([#375](https://github.com/Easonliuuuuu/vsfleet/issues/375)) ([0ba77bb](https://github.com/Easonliuuuuu/vsfleet/commit/0ba77bb2ff5fc6e4911f95722a7a6cdaea7a1935))
* **compatibility:** attach RVTools dvPort rows when the sheet has no Datacenter column ([#389](https://github.com/Easonliuuuuu/vsfleet/issues/389)) ([71dae15](https://github.com/Easonliuuuuu/vsfleet/commit/71dae15dc749f9da342ee418496a53494ab6c287))
* **compatibility:** stream XLSX export worksheets instead of holding every cell in memory ([#390](https://github.com/Easonliuuuuu/vsfleet/issues/390)) ([a91e496](https://github.com/Easonliuuuuu/vsfleet/commit/a91e496e1f415eb5da9087536b7483b42e9eeadd))
* **release:** publish Homebrew formula to Formula/ and Scoop manifest to bucket/ ([#363](https://github.com/Easonliuuuuu/vsfleet/issues/363)) ([ad8ccb6](https://github.com/Easonliuuuuu/vsfleet/commit/ad8ccb60444484ba3eaf6e351905cd6e888139b4))
* **tui:** diagnose a prompt-password context without failing or asking twice ([#428](https://github.com/Easonliuuuuu/vsfleet/issues/428)) ([572bf06](https://github.com/Easonliuuuuu/vsfleet/commit/572bf06e493aee3420d66ed125682a2dfabe4bb1))
* **tui:** make the folder view discoverable and show vApps as vApps ([#412](https://github.com/Easonliuuuuu/vsfleet/issues/412)) ([30648b2](https://github.com/Easonliuuuuu/vsfleet/commit/30648b231a7b7e95c04965cf87cce77088f3f1be))
* **tui:** mark timeline events from before the first run ([#379](https://github.com/Easonliuuuuu/vsfleet/issues/379)) ([834557f](https://github.com/Easonliuuuuu/vsfleet/commit/834557fcceaba4a4b8bd3c13a3f01fb0f165cb68))
* **tui:** offer the timeline hint only on VM details ([#373](https://github.com/Easonliuuuuu/vsfleet/issues/373)) ([4c5ea1f](https://github.com/Easonliuuuuu/vsfleet/commit/4c5ea1f4d8d280ed4c6b5128b6134465d2a61847))
* **tui:** open the viewed VM's own timeline when its name repeats ([#422](https://github.com/Easonliuuuuu/vsfleet/issues/422)) ([a0233c1](https://github.com/Easonliuuuuu/vsfleet/commit/a0233c19f8d992cdda4838498d733d7e40f7d46a))
* **tui:** place vCenter events by the vCenter's clock in the combined timeline ([#380](https://github.com/Easonliuuuuu/vsfleet/issues/380)) ([d9df3d5](https://github.com/Easonliuuuuu/vsfleet/commit/d9df3d50315d48eafd2c1cf348b3343d8ec2eaa1))
* **tui:** print help instead of failing when launched without a terminal ([#424](https://github.com/Easonliuuuuu/vsfleet/issues/424)) ([07b23a9](https://github.com/Easonliuuuuu/vsfleet/commit/07b23a9f745d49567060f9f56fd35fcb69c2ebbc))
* **tui:** read each vCenter's VM events once in the timeline ([#376](https://github.com/Easonliuuuuu/vsfleet/issues/376)) ([9bd6b9b](https://github.com/Easonliuuuuu/vsfleet/commit/9bd6b9b57203bbaf25dc8aaeb3558a316fa6d527))
* **tui:** show vCenter's message as event detail and widen the BY column ([#377](https://github.com/Easonliuuuuu/vsfleet/issues/377)) ([110bd20](https://github.com/Easonliuuuuu/vsfleet/commit/110bd2006a6063e3e2bf754cbb6d754e544667ca))
* **tui:** stop Trends bars fusing and fill the terminal width ([#430](https://github.com/Easonliuuuuu/vsfleet/issues/430)) ([9ea89c7](https://github.com/Easonliuuuuu/vsfleet/commit/9ea89c79620077db8b595539181eaf699e8f6d44))
* **tui:** tidy VM event details and show when task history is unreadable ([#388](https://github.com/Easonliuuuuu/vsfleet/issues/388)) ([1b95c05](https://github.com/Easonliuuuuu/vsfleet/commit/1b95c054bebec28dda67ebcd60f0e2ae9242c029))
* **vsphere:** place VMs inside a vApp under their vApp's folder ([#410](https://github.com/Easonliuuuuu/vsfleet/issues/410)) ([cf2a3b4](https://github.com/Easonliuuuuu/vsfleet/commit/cf2a3b4b41248328550ae70370101bd76d1ae242))
* **vsphere:** read a deleted VM's events through stored history ([#381](https://github.com/Easonliuuuuu/vsfleet/issues/381)) ([129e2aa](https://github.com/Easonliuuuuu/vsfleet/commit/129e2aa5416bcc9ba2ff5d129cc929fdcb159d6b))
* **vsphere:** show failed VM tasks as failed in VM events ([#378](https://github.com/Easonliuuuuu/vsfleet/issues/378)) ([d3cca13](https://github.com/Easonliuuuuu/vsfleet/commit/d3cca130058eca1419dbd7f565f3abf362f0f173))

## [0.6.2](https://github.com/Easonliuuuuu/vsfleet/compare/v0.6.1...v0.6.2) (2026-10-10)


### Features

* **assessment:** add a datastore-host-coverage health rule ([#333](https://github.com/Easonliuuuuu/vsfleet/issues/333)) ([be0d561](https://github.com/Easonliuuuuu/vsfleet/commit/be0d5611a01d631d14c22cb7b5fbfa7db347bcde))
* **assessment:** capture vApp allocation and list vApps on vRP ([edc1da4](https://github.com/Easonliuuuuu/vsfleet/commit/edc1da4746f54c3c410b786c28d6c714294b5e3b)), closes [#276](https://github.com/Easonliuuuuu/vsfleet/issues/276)
* **config:** offer every credential source when the OS keyring is unavailable ([#353](https://github.com/Easonliuuuuu/vsfleet/issues/353)) ([2a28e80](https://github.com/Easonliuuuuu/vsfleet/commit/2a28e80f45b46ca15a45f88b3b53cb154cf43a1b))
* **release:** support Homebrew formula, Linux packages, and Scoop ([fc0fc16](https://github.com/Easonliuuuuu/vsfleet/commit/fc0fc1604b55f3423af848b9f711b39d63c9b978))
* **tui:** add a host network page and a VLAN map ([#345](https://github.com/Easonliuuuuu/vsfleet/issues/345)) ([e6a6594](https://github.com/Easonliuuuuu/vsfleet/commit/e6a6594dbd1fd00f5bd959de1244c14517840fa7))
* **tui:** add cluster workspace with Summary, Hosts & VMs and Storage pages ([#322](https://github.com/Easonliuuuuu/vsfleet/issues/322)) ([675c5bb](https://github.com/Easonliuuuuu/vsfleet/commit/675c5bb8da9d0a6ec8bdf9f877e1af63530a234b))
* **tui:** add disk, network and contention pages to the VM dashboard ([9e85094](https://github.com/Easonliuuuuu/vsfleet/commit/9e8509443b285705ef3270e1c1aaa7f36b3f061c))
* **tui:** chart a vApp by adding up its member VMs ([8891d61](https://github.com/Easonliuuuuu/vsfleet/commit/8891d6138ec4775b7aae382dae37d3af78f607f3))
* **tui:** check for new releases and offer to upgrade at launch ([#357](https://github.com/Easonliuuuuu/vsfleet/issues/357)) ([f415631](https://github.com/Easonliuuuuu/vsfleet/commit/f415631928f888a7602b306572efc9b77877c67f))
* **tui:** explain and fix a missing password source ([#355](https://github.com/Easonliuuuuu/vsfleet/issues/355)) ([95a7cd4](https://github.com/Easonliuuuuu/vsfleet/commit/95a7cd4dc80dd81c950b719dd1c7970c456476cc))
* **tui:** group networks by switch and add a switch workspace ([0d18f14](https://github.com/Easonliuuuuu/vsfleet/commit/0d18f1420bcc570c4327cf642e7980efa80094b4))
* **tui:** group networks by switch and add a switch workspace ([52c6b90](https://github.com/Easonliuuuuu/vsfleet/commit/52c6b90db6047ddb75bae5d1a74e7120f5a87969))
* **tui:** play a welcome animation on first run and after upgrades ([#356](https://github.com/Easonliuuuuu/vsfleet/issues/356)) ([063434d](https://github.com/Easonliuuuuu/vsfleet/commit/063434d83098ed41e3e98ea547cc1d87cdbb4127))
* **tui:** refresh the open VM dashboard and label chart axes with times ([0f56e45](https://github.com/Easonliuuuuu/vsfleet/commit/0f56e45fec28531be22fbb40b3639bc1ac36eec7))
* **tui:** show triggered alarms on the cluster Summary page ([#332](https://github.com/Easonliuuuuu/vsfleet/issues/332)) ([91de908](https://github.com/Easonliuuuuu/vsfleet/commit/91de908958509a5af8b811b4365951609c38a329))
* **tui:** turn the VM detail pane into a small performance dashboard ([4cb3fa8](https://github.com/Easonliuuuuu/vsfleet/commit/4cb3fa8b1a6c9b6d69fa13b5f91048ab66b2d476))
* **vsphere:** read VMkernel adapters' IPv6 addresses ([#347](https://github.com/Easonliuuuuu/vsfleet/issues/347)) ([625ad6b](https://github.com/Easonliuuuuu/vsfleet/commit/625ad6b6a319acac790d9a9ade85277be80b270c))


### Bug Fixes

* **assessment:** query only selected VM history ([#337](https://github.com/Easonliuuuuu/vsfleet/issues/337)) ([0361626](https://github.com/Easonliuuuuu/vsfleet/commit/03616269eb468b11776e66452d8786e179ef8973))
* **assessment:** read VM performance at vCenter's default statistics level ([#339](https://github.com/Easonliuuuuu/vsfleet/issues/339)) ([005e007](https://github.com/Easonliuuuuu/vsfleet/commit/005e007eb4037a78d4a9f7098b5faa527d106c9a))
* **ci:** account for vapps in multi-vcenter inventory test ([d84a175](https://github.com/Easonliuuuuu/vsfleet/commit/d84a175547489d44086680977968f51611534e2f))
* **ci:** check release archives one pattern at a time ([4249d77](https://github.com/Easonliuuuuu/vsfleet/commit/4249d77a132fb38522dc572deb558ddc5363d225))
* **ci:** make the release snapshot and Kubernetes e2e pass reliably ([8b2ca63](https://github.com/Easonliuuuuu/vsfleet/commit/8b2ca63b1be18615b6c6e0b45b419041110dc635))
* **compatibility:** align VMkernel port group header with RVTools ([68587f6](https://github.com/Easonliuuuuu/vsfleet/commit/68587f6719ea9288b9cab2e293cc05dfea24eeea))
* **compatibility:** import RVTools dvPort keys from object IDs ([d751088](https://github.com/Easonliuuuuu/vsfleet/commit/d751088252129a6e9a2d86792966bc4dae9d53fe))
* **compatibility:** join RVTools multipaths by host name ([8e3da79](https://github.com/Easonliuuuuu/vsfleet/commit/8e3da796062d329af01ab91fb5b89939244228c7))
* **compatibility:** preserve RVTools metadata capture timestamps ([f589c05](https://github.com/Easonliuuuuu/vsfleet/commit/f589c051b5736aabeda35b1ca7676ef09ef8be79))
* **other:** skip directory Include targets and fix the literal-alias fuzz oracle ([#319](https://github.com/Easonliuuuuu/vsfleet/issues/319)) ([62cf546](https://github.com/Easonliuuuuu/vsfleet/commit/62cf546d2f413b3ade434e4fa8faf43c2f15299e))
* **tui:** distinguish disconnected cluster hosts ([#338](https://github.com/Easonliuuuuu/vsfleet/issues/338)) ([171ab5a](https://github.com/Easonliuuuuu/vsfleet/commit/171ab5a9c04d1e9265b7bf73f751dc963fc6ca7f))
* **tui:** explain trends excluded by partial assessments ([e0b8c04](https://github.com/Easonliuuuuu/vsfleet/commit/e0b8c04208b45545b9cd3bbe339207473d6ef757))
* **tui:** fit every footer key line to the minimum width ([ed78197](https://github.com/Easonliuuuuu/vsfleet/commit/ed781977e19f79034d2fa4e60bc2405c1f53ff85))
* **tui:** fit search, path and health columns to their content ([84800e4](https://github.com/Easonliuuuuu/vsfleet/commit/84800e44f04ead7432df010d579fdea86045d06f))
* **tui:** fit the Changes footer in 80 columns and make help follow the history hub ([365ca5e](https://github.com/Easonliuuuuu/vsfleet/commit/365ca5e189681479d726ea4a0b04a1493e21186d))
* **tui:** fit the Health subtitle and keep datastore search file names ([b481cac](https://github.com/Easonliuuuuu/vsfleet/commit/b481cacb4246fda60eed44a60c0e4aad175888c5)), closes [#303](https://github.com/Easonliuuuuu/vsfleet/issues/303) [#304](https://github.com/Easonliuuuuu/vsfleet/issues/304)
* **tui:** improve VM dashboard wrapping and footer context ([6266a9d](https://github.com/Easonliuuuuu/vsfleet/commit/6266a9d9bf73e204cf458929ed05e5c8b758516a))
* **tui:** keep the host VMkernel table in its columns ([#346](https://github.com/Easonliuuuuu/vsfleet/issues/346)) ([349d646](https://github.com/Easonliuuuuu/vsfleet/commit/349d6469da88be64d97783fb63d8b268fbb49229))
* **tui:** keep VM dashboard values whole and page tabs inside the column ([ab084c2](https://github.com/Easonliuuuuu/vsfleet/commit/ab084c2ec91468128aba1cd816b24f28cc15b120))
* **tui:** keep VM performance charts and rows from running together ([#335](https://github.com/Easonliuuuuu/vsfleet/issues/335)) ([a5ff6f7](https://github.com/Easonliuuuuu/vsfleet/commit/a5ff6f73e60495c86485dcdf8f28bcf794650d84))
* **tui:** let the datastore find prompt receive q and ? keystrokes ([75bef62](https://github.com/Easonliuuuuu/vsfleet/commit/75bef6206c8fa1e34db7a0c3b7d4133101fd5921))
* **tui:** list critical health findings first and keep OBJECT visible at 80 columns ([b9b9286](https://github.com/Easonliuuuuu/vsfleet/commit/b9b9286170a05b428709b55de52c73580101c774))
* **tui:** log in again after a lost session and add context logout ([#336](https://github.com/Easonliuuuuu/vsfleet/issues/336)) ([0300d1f](https://github.com/Easonliuuuuu/vsfleet/commit/0300d1fd5f806de992a960055c47bb120245c575))
* **tui:** mark the cursor row with a glyph so it survives NO_COLOR ([ec5431d](https://github.com/Easonliuuuuu/vsfleet/commit/ec5431dadda39013f0e55be436691c8115b3ce20))
* **tui:** name the vCenters the all-vCenters table has not loaded ([48b94a5](https://github.com/Easonliuuuuu/vsfleet/commit/48b94a5670fd8304db4323b94daaf882641fea53))
* **tui:** polish host bars, range hint, help, filter count and alignment ([7829cc8](https://github.com/Easonliuuuuu/vsfleet/commit/7829cc84345c69601465057d34bcf53715d2749f))
* **tui:** report connection failures once with a diagnosis hint ([1a4ab67](https://github.com/Easonliuuuuu/vsfleet/commit/1a4ab67cfaa39dea2c888d4ae0222c647f89c546))
* **tui:** run the VM detail divider to the bottom of the pane ([#343](https://github.com/Easonliuuuuu/vsfleet/issues/343)) ([0b242c7](https://github.com/Easonliuuuuu/vsfleet/commit/0b242c7268597ff01ac62f19f895197036c2e545))
* **tui:** show only the keys that work while a text input has focus ([c2a69ad](https://github.com/Easonliuuuuu/vsfleet/commit/c2a69adc12ff108046a680c057b3f6463c4aa1a0))
* **tui:** show the demo badge on history and search headers ([c8e039f](https://github.com/Easonliuuuuu/vsfleet/commit/c8e039f68288ea9941dc5d0ca6c00f9d43f9fa1f))
* **tui:** start the action popup on a runnable action ([7c67cbb](https://github.com/Easonliuuuuu/vsfleet/commit/7c67cbb7d616ff1605f98bced7098334af702e06))
* **tui:** stop comparing host usage with effective capacity ([#329](https://github.com/Easonliuuuuu/vsfleet/issues/329)) ([2d678f6](https://github.com/Easonliuuuuu/vsfleet/commit/2d678f64d3a2d71bdac885b2e5e6033edd43d835)), closes [#326](https://github.com/Easonliuuuuu/vsfleet/issues/326)
* **tui:** stop showing the query line on detail pages ([#334](https://github.com/Easonliuuuuu/vsfleet/issues/334)) ([9aafc55](https://github.com/Easonliuuuuu/vsfleet/commit/9aafc55c2e1a47647604113399b0cd14db777645))
* **tui:** tighten the datastore table columns ([#350](https://github.com/Easonliuuuuu/vsfleet/issues/350)) ([62a4266](https://github.com/Easonliuuuuu/vsfleet/commit/62a42667377e029d572da088481ff2b656ff9fc0))
* **tui:** tighten the vApp table columns ([#351](https://github.com/Easonliuuuuu/vsfleet/issues/351)) ([387f5a0](https://github.com/Easonliuuuuu/vsfleet/commit/387f5a07f357f97e0ed9608798182f7e40ea0ec6))
* **tui:** tighten the VM, template and host table columns ([#349](https://github.com/Easonliuuuuu/vsfleet/issues/349)) ([75d0d3f](https://github.com/Easonliuuuuu/vsfleet/commit/75d0d3ff49cc3af2910d2d7702c97c80dad5ec51))
* **tui:** use consistent operator wording across screens ([8709bf5](https://github.com/Easonliuuuuu/vsfleet/commit/8709bf5d82d63a6ef330d820b8c57c0bc8ea4d33))

## [0.6.1](https://github.com/Easonliuuuuu/vsfleet/compare/v0.6.0...v0.6.1) (2026-10-02)


### Features

* **assessment:** add opt-in datastore file inventory and vFileInfo export ([1ccce3f](https://github.com/Easonliuuuuu/vsfleet/commit/1ccce3f5cd947863438f891aea12002905e02f8d)), closes [#219](https://github.com/Easonliuuuuu/vsfleet/issues/219)
* **assessment:** add stable metadata export and saved tag-based reports ([0dc29b1](https://github.com/Easonliuuuuu/vsfleet/commit/0dc29b11b4790d08c46fb4a309e8e9f453388599)), closes [#217](https://github.com/Easonliuuuuu/vsfleet/issues/217)
* **assessment:** capture source identity and export RVTools vSource sheet ([f0bce2f](https://github.com/Easonliuuuuu/vsfleet/commit/f0bce2fa11e332d1d5068b932851fbc351df058a)), closes [#218](https://github.com/Easonliuuuuu/vsfleet/issues/218)
* **assessment:** collect bounded VM performance history for sizing ([281c42f](https://github.com/Easonliuuuuu/vsfleet/commit/281c42fce47f0e48b352e554b245efd1a434ce51))
* **assessment:** collect opt-in license metadata and export key-safe vLicense ([ab073c8](https://github.com/Easonliuuuuu/vsfleet/commit/ab073c886a9d593d30feaf3339cd8da718300221)), closes [#220](https://github.com/Easonliuuuuu/vsfleet/issues/220)
* **cli:** add datastore files list/find commands ([1d06f6e](https://github.com/Easonliuuuuu/vsfleet/commit/1d06f6eb53bd3e63b74be86d6f5874ab9fbccfff))
* **cli:** add show commands and expose collected infrastructure subresources ([73b363c](https://github.com/Easonliuuuuu/vsfleet/commit/73b363cd7084d2ca7e3599763de03f0998d42bee)), closes [#158](https://github.com/Easonliuuuuu/vsfleet/issues/158)
* **cli:** make the command tree discoverable from the terminal ([4caf716](https://github.com/Easonliuuuuu/vsfleet/commit/4caf7161b632e63b434b4f0140b012e3d4642207))
* **demo:** generate a production-scale estate with five-run history ([7ac10d1](https://github.com/Easonliuuuuu/vsfleet/commit/7ac10d1ce2c442ae037535389896b339a9c58e00))
* **history.go:** lay out Trends by section and let it scroll ([b984c81](https://github.com/Easonliuuuuu/vsfleet/commit/b984c814ccc79346b6332d875b88dff1dbadff00))
* **import:** add RVTools XLSX import into assessment history ([6321fcc](https://github.com/Easonliuuuuu/vsfleet/commit/6321fcc896b00dc40af886f7f86700b95ba920e1))
* **query:** add metadata-aware inventory filtering ([7f47d52](https://github.com/Easonliuuuuu/vsfleet/commit/7f47d527fe205621457c52904af2bbf91a80a35b))
* **report:** add scoped sharing profiles and deterministic pseudonymization ([66e5fd2](https://github.com/Easonliuuuuu/vsfleet/commit/66e5fd2a6b95e3b72a23c77ce901d4ad22f8ad0f))
* **report:** export vCD and vUSB worksheets ([ca4f9da](https://github.com/Easonliuuuuu/vsfleet/commit/ca4f9dad337250decf2569fb6c679d28ff4238b4))
* **rvimport:** never let missing workbook evidence improve a verdict ([426febf](https://github.com/Easonliuuuuu/vsfleet/commit/426febfd81957134cf186914d2a54ba8b5c775b1))
* **sizing:** evaluate destination capacity with offline sizing scenarios ([04dc596](https://github.com/Easonliuuuuu/vsfleet/commit/04dc596bb82de6419c8225a8bcc94c24cd53ee74))
* **ssh:** discover OpenSSH aliases and remember per-VM destinations ([d69a0f7](https://github.com/Easonliuuuuu/vsfleet/commit/d69a0f726cc9ec662904bd41ca8f02023d1b67a8))
* **ssh:** route VM handoff by context and destination CIDR ([c72b808](https://github.com/Easonliuuuuu/vsfleet/commit/c72b8087371f2637cc966a16f0484cc5bd84aa62)), closes [#178](https://github.com/Easonliuuuuu/vsfleet/issues/178)
* **tui:** add remembered SSH identity selection ([ffb422b](https://github.com/Easonliuuuuu/vsfleet/commit/ffb422b59b3d199f04484b609ab85ea590fbe59f))
* **tui:** move selection with arrow keys while the filter is focused ([eb3217a](https://github.com/Easonliuuuuu/vsfleet/commit/eb3217a897c049e1d84c5dae88acad019d9b4461))
* **tui:** show the real ssh user and let it be chosen per machine ([e55e6b6](https://github.com/Easonliuuuuu/vsfleet/commit/e55e6b626e6c236e6ceedf654ce1b2d2e90a2f85))


### Bug Fixes

* **assessment_perf.go:** fail perf collect -o json when every context fails ([b6573ee](https://github.com/Easonliuuuuu/vsfleet/commit/b6573ee36eec9298743eb3516d3a202d7cd0cd02))
* **assessment:** mark permission-hidden inventory partial, not clean ([31ca81d](https://github.com/Easonliuuuuu/vsfleet/commit/31ca81d011cf652be4531388856024b1d2128a6c)), closes [#202](https://github.com/Easonliuuuuu/vsfleet/issues/202)
* **assessment:** name the missing privilege when datastore browse is denied ([01e0f22](https://github.com/Easonliuuuuu/vsfleet/commit/01e0f22a997e2851ed7836814b7fd410779f39cf))
* **assessment:** render snapshot ages in compact units ([203e9dc](https://github.com/Easonliuuuuu/vsfleet/commit/203e9dc86e9ecb036a27160c6bffcf2a3b670954))
* **capacity.go:** list multi-datastore VMs only under datastores they use ([985b922](https://github.com/Easonliuuuuu/vsfleet/commit/985b922b45f2a0bcb59e629ea73aba16f4107b51)), closes [#201](https://github.com/Easonliuuuuu/vsfleet/issues/201)
* **ci:** make automatic labels follow explicit components ([10bcd7f](https://github.com/Easonliuuuuu/vsfleet/commit/10bcd7feacaa3c04740b88a308e7980fb7fa57f9))
* **cli:** reject invalid scope, run IDs, non-finite thresholds, and topology depth ([cc99460](https://github.com/Easonliuuuuu/vsfleet/commit/cc99460d8ff79ca11d69b482aa87a96db3f46bb5)), closes [#157](https://github.com/Easonliuuuuu/vsfleet/issues/157)
* **cli:** show empty datastore files as 0B instead of unknown ([cb66403](https://github.com/Easonliuuuuu/vsfleet/commit/cb66403fb77e71cd5d1705323e83dfe820c61ef2)), closes [#193](https://github.com/Easonliuuuuu/vsfleet/issues/193)
* **cluster.go:** read cluster capacity through the summary interface ([684b391](https://github.com/Easonliuuuuu/vsfleet/commit/684b391a1c672b9be3903d84173fe7631626ee24)), closes [#203](https://github.com/Easonliuuuuu/vsfleet/issues/203)
* **datastore_browse.go:** report on-disk VMDK size in the orphan scan ([abc8064](https://github.com/Easonliuuuuu/vsfleet/commit/abc80641ad156e976b4116e5a78f5ba960152e21))
* **datastore_files.go:** keep the inventory filter out of the datastore browser ([6a0a949](https://github.com/Easonliuuuuu/vsfleet/commit/6a0a94968d00bc5cd8a1e8f569f2e3816564ad91)), closes [#225](https://github.com/Easonliuuuuu/vsfleet/issues/225)
* **datastore_files.go:** show disk label and backing path in VMDK inspector ([e6c1bbb](https://github.com/Easonliuuuuu/vsfleet/commit/e6c1bbb7590729595b2b29051ba1465e8e5f2c05)), closes [#227](https://github.com/Easonliuuuuu/vsfleet/issues/227)
* **datastore_files.go:** show listing modification times in local time ([d8b3123](https://github.com/Easonliuuuuu/vsfleet/commit/d8b31234621ffc01f0d406ac21840e098879e867)), closes [#226](https://github.com/Easonliuuuuu/vsfleet/issues/226)
* **diff.go:** fingerprint migration-relevant disk fields so collector upgrades are not changes ([4153624](https://github.com/Easonliuuuuu/vsfleet/commit/4153624c2b115338c5b82b079fde63b92efcf5f7))
* **diff.go:** report migration configuration changes per sub-field ([82ae5a9](https://github.com/Easonliuuuuu/vsfleet/commit/82ae5a9bb0d43d3e9370552b71382011286da5f9))
* **dvswitch.go:** invert rolling order when reporting failback ([f3ed582](https://github.com/Easonliuuuuu/vsfleet/commit/f3ed582a73b780edfbf88f382e536d4ceb0a2dd6))
* **health:** ignore automatic CPU topology in findings ([2a69ec0](https://github.com/Easonliuuuuu/vsfleet/commit/2a69ec0c5f189f49de8042641016fc65727f0547))
* **metadata.go:** honor the pinned TLS thumbprint for tag lookups ([619b92e](https://github.com/Easonliuuuuu/vsfleet/commit/619b92e4f5b5a65abb4abcacb20fc136d7fef236)), closes [#190](https://github.com/Easonliuuuuu/vsfleet/issues/190)
* **orphans.go:** print the datastore prefix once in orphan output ([8b8adc4](https://github.com/Easonliuuuuu/vsfleet/commit/8b8adc4878e2234d8d8c3f634b9bbdbcba5f9a92)), closes [#191](https://github.com/Easonliuuuuu/vsfleet/issues/191)
* **report:** align RVTools 4.8 workbook structure ([#213](https://github.com/Easonliuuuuu/vsfleet/issues/213)) ([4515828](https://github.com/Easonliuuuuu/vsfleet/commit/4515828fe205958d8b892b9ee5fd99715d9d39cc))
* **report:** satisfy staticcheck in device ordering ([23e03c8](https://github.com/Easonliuuuuu/vsfleet/commit/23e03c8c4d6d90dac6a314cf2571ed9a49f32e18))
* **rows.go:** widen Hosts CPU and MEMORY columns so capacity is not truncated ([4002601](https://github.com/Easonliuuuuu/vsfleet/commit/4002601fdb4cd06c4471f26b909f58f314089225))
* **rules.go:** skip uplink port groups in dvportgroup-promiscuous ([be63e53](https://github.com/Easonliuuuuu/vsfleet/commit/be63e53cafa2bf41615ae24d44d34481f87fce78))
* **rvimport:** support RVTools 4.8 headers and metadata ([bfd8fa5](https://github.com/Easonliuuuuu/vsfleet/commit/bfd8fa5befdf10d839d672a651a5299e282a806b)), closes [#206](https://github.com/Easonliuuuuu/vsfleet/issues/206)
* **testbed:** choose available scenario ports ([9e97e26](https://github.com/Easonliuuuuu/vsfleet/commit/9e97e26e47dcc478aa551f7810ecf0063c3560aa))
* **testbed:** pin the scenario harness to UTC so goldens are portable ([40feaf6](https://github.com/Easonliuuuuu/vsfleet/commit/40feaf670b6ddffb4219e61fbed99e46e425c2f9))
* **tui:** default scoped History Changes to runs that reached the context ([b7f203a](https://github.com/Easonliuuuuu/vsfleet/commit/b7f203aca55025671921a9d54229ac2296cad218)), closes [#224](https://github.com/Easonliuuuuu/vsfleet/issues/224)
* **tui:** keep the key hints on the bottom row of short screens ([46a1bf4](https://github.com/Easonliuuuuu/vsfleet/commit/46a1bf4b7898df0d8f40a7d80ef4a03e262f6292))
* **tui:** keep Trends key hints in the footer ([a9f45b8](https://github.com/Easonliuuuuu/vsfleet/commit/a9f45b8b852dcadf96e03ecc4c23abd9d05d223e))
* **tui:** move the History Runs pane key hints into the footer ([e4514e3](https://github.com/Easonliuuuuu/vsfleet/commit/e4514e342463202f05c95d44abac677e0fdcc9b6))
* **tui:** scope History changes and trends to the vCenter in scope ([306531a](https://github.com/Easonliuuuuu/vsfleet/commit/306531a7aee3a0e81123f77846b02269c2cfe236))
* **tui:** show tab/shift+tab as the history pane switch hint ([9503c81](https://github.com/Easonliuuuuu/vsfleet/commit/9503c81c61b4d9c71425d4cc676f246f35a2ced3))
* **vsphere:** pass the connection test with a ReadOnly account ([442d505](https://github.com/Easonliuuuuu/vsfleet/commit/442d505d4d4583ea58cb823e5f59bbdb71d8a782)), closes [#189](https://github.com/Easonliuuuuu/vsfleet/issues/189)
* **vsphere:** resolve distributed port group names for VM NICs ([3f7979e](https://github.com/Easonliuuuuu/vsfleet/commit/3f7979e2819cd051540bba861d1d997e6a4f5f7c))

## [0.6.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.5.0...v0.6.0) (2026-09-12)


### ⚠ BREAKING CHANGES

* **health:** health --fail-on-findings --severity warning now fails only on verified-unreferenced orphan VMDKs; suspected and referenced-other-context results are informational, and incomplete coverage is unknown.

### Features

* **assessment:** attribute datastore growth and project thresholds ([17542e7](https://github.com/Easonliuuuuu/vsfleet/commit/17542e794fbabe01eeff899dabd8b8d6db4d8d7a))
* **assessment:** persist VM templates in captures ([4aa5729](https://github.com/Easonliuuuuu/vsfleet/commit/4aa572955cf3761e675fef8efffd30bcad935fdc))
* **cli:** add assessment orphans drill-down ([15aab1c](https://github.com/Easonliuuuuu/vsfleet/commit/15aab1c739ceeac22cffa500185d18faa036fbd4))
* **cli:** add offline VM decommission checks ([24a2af3](https://github.com/Easonliuuuuu/vsfleet/commit/24a2af395da1bf45a6121f9fafa289474fff7ff5))
* **config:** record the parent context a nested context was added from ([bd66eb7](https://github.com/Easonliuuuuu/vsfleet/commit/bd66eb7d0b73c026b7d31be49a067ee776e13d6e))
* **health:** add migration readiness assessment ([95272f4](https://github.com/Easonliuuuuu/vsfleet/commit/95272f41234a38323848d36be879768d7dabcf67))
* **health:** add persisted assessment health findings ([48df5c3](https://github.com/Easonliuuuuu/vsfleet/commit/48df5c354bca3159b7faf7e06f4cbe8b03b51519))
* **health:** classify orphan VMDK confidence across the estate ([e01ee22](https://github.com/Easonliuuuuu/vsfleet/commit/e01ee222f4a2b8a448dc07d9883caedfdfcb59e7))
* **health:** detect connected CD-ROM and USB devices ([769a633](https://github.com/Easonliuuuuu/vsfleet/commit/769a633c6edd620f4e30281a0b82d6e8c7462a76))
* **health:** detect inaccessible and orphaned VMs ([078ece7](https://github.com/Easonliuuuuu/vsfleet/commit/078ece7956d513478b988047af5648bab6acae27))
* **health:** expand migration readiness evidence ([4feb022](https://github.com/Easonliuuuuu/vsfleet/commit/4feb02214f86e927170d7f3f696a7d35a4e71dd0))
* **health:** report orphaned VMs and zombie VMDKs ([0d9bb73](https://github.com/Easonliuuuuu/vsfleet/commit/0d9bb7311a95130a15ed871d198d717f00920334))
* **network:** compare cross-cluster migration readiness ([79e4f3f](https://github.com/Easonliuuuuu/vsfleet/commit/79e4f3f3ff99ab7261ff0070a9b570f743f6aecb))
* **report:** export resource pools as vRP ([e658225](https://github.com/Easonliuuuuu/vsfleet/commit/e6582256ee707118324550c2e0c224b7f6dfb730))
* run headless, report partial captures, and describe the export profile ([b67a3e1](https://github.com/Easonliuuuuu/vsfleet/commit/b67a3e143cc12bedc200e7e77d7a59122e7f80ec))
* **topology:** add cross-vCenter relationship queries ([7d9397e](https://github.com/Easonliuuuuu/vsfleet/commit/7d9397eeac76599152389bbdc255ac1aacdbb061))
* **tui:** add a nested vCenter as a context from a VM's detail pane ([8072d07](https://github.com/Easonliuuuuu/vsfleet/commit/8072d07474a7652bacd1afdd1bc36dc529386b8a))
* **tui:** add read-only datastore file browser and search ([ed85f61](https://github.com/Easonliuuuuu/vsfleet/commit/ed85f615ca9bf92da22b505b060ba98628d32650))
* **tui:** add SSH, browser, copy, and jump actions to the detail pane ([fa624cb](https://github.com/Easonliuuuuu/vsfleet/commit/fa624cb0907cf2df5c5a5fd80047defe92de47c6))
* **tui:** connect datastore files to VM ownership evidence ([7397e9f](https://github.com/Easonliuuuuu/vsfleet/commit/7397e9f18fcaa20c8806035a1ce78b02f6d92901))
* **tui:** rank history changes by migration impact on a run axis ([d945b38](https://github.com/Easonliuuuuu/vsfleet/commit/d945b38fc17aa4447bf93c1e6d32ee55c8aaed18))
* **vsphere:** browse datastore disk files on demand ([006a1c8](https://github.com/Easonliuuuuu/vsfleet/commit/006a1c8f586a1b20891296d701a0ffc9bdb14eef))
* **vsphere:** collect datastore backing identity ([2274e9f](https://github.com/Easonliuuuuu/vsfleet/commit/2274e9fdd039b68bedb97e1d08e4db907374df87))
* **vsphere:** collect distributed switch inventory ([2d51390](https://github.com/Easonliuuuuu/vsfleet/commit/2d513908de984680b008d447e0a24777294404e7))
* **vsphere:** collect host storage and network inventory ([59ae488](https://github.com/Easonliuuuuu/vsfleet/commit/59ae488da280a6f7b8dd6fda33ece4937d6fbf3b))


### Bug Fixes

* **assessment:** use total host CPU capacity in metric projection and trends ([3118271](https://github.com/Easonliuuuuu/vsfleet/commit/3118271744adf7235573918830a7b111cc69ec7a))
* **capacity.go:** stop leaking NUL-delimited context keys into blindness diagnostics ([edba631](https://github.com/Easonliuuuuu/vsfleet/commit/edba6319afa530906ab4028fdee450438393a039))
* **cli:** close the history database when a command finishes ([370a05e](https://github.com/Easonliuuuuu/vsfleet/commit/370a05e28d7a9af62c6736c01034cfc0f0ee77d9))
* **cli:** honor context selectors for stored assessments ([fa5adfb](https://github.com/Easonliuuuuu/vsfleet/commit/fa5adfb82b5dd9b3577e5386d1d382b815395faa))
* **decommission:** rename clean verdict so it never reads as delete authorization ([122b07d](https://github.com/Easonliuuuuu/vsfleet/commit/122b07d8ba747a56de01bb7230b02b6b6f6f0183)), closes [#98](https://github.com/Easonliuuuuu/vsfleet/issues/98)
* **demo:** disable context management and add-vcenter actions in demo UI ([0d00dc7](https://github.com/Easonliuuuuu/vsfleet/commit/0d00dc7bef8d413397d6c65f78e62488a3d2fc5f))
* **demo:** wire seeded assessment history into standalone launcher ([9584754](https://github.com/Easonliuuuuu/vsfleet/commit/9584754483c40c4226de5f65cd1480832ab73cae))
* **health:** exclude local storage from path redundancy findings ([#132](https://github.com/Easonliuuuuu/vsfleet/issues/132)) ([7c660cf](https://github.com/Easonliuuuuu/vsfleet/commit/7c660cf9821a57e3c7fa649d55140400cca1983b))
* **health:** remove obsolete orphan matchers ([ab9255c](https://github.com/Easonliuuuuu/vsfleet/commit/ab9255c37225793e16b5ad7074d7212b173caae1))
* **health:** satisfy staticcheck partition sorting ([3986e71](https://github.com/Easonliuuuuu/vsfleet/commit/3986e71b555e38ddfde3fa22a67ea296e26c521b))
* **health:** stop treating VMXNET3 UPT as passthrough ([b5c8e00](https://github.com/Easonliuuuuu/vsfleet/commit/b5c8e006529b5a1d91875ca63189c078bb63124a))
* **history.go:** restore browse filter placeholder on every History exit ([1e7f6e6](https://github.com/Easonliuuuuu/vsfleet/commit/1e7f6e634c318d255d024e8c53dafe504a6bc2e4))
* **kubernetes:** prepare kind hostPath permissions ([5ebc5e4](https://github.com/Easonliuuuuu/vsfleet/commit/5ebc5e4a520b87bf79aa7477fc30aa486747f1de))
* **kubernetes:** provide temporary storage for vcsim ([0a013bc](https://github.com/Easonliuuuuu/vsfleet/commit/0a013bc62a26f5a3a5df04dd0fcef73cfc2efb2d))
* **kubernetes:** tolerate interleaved partial diagnostics ([f278e68](https://github.com/Easonliuuuuu/vsfleet/commit/f278e6850c59d222e73d5adfc32fadb7ba64531c))
* **lint:** resolve Staticcheck findings ([1f900f1](https://github.com/Easonliuuuuu/vsfleet/commit/1f900f1cafa7844e01b4b6eed897cf9a58b77440))
* **orphans:** report scan coverage so missing browse evidence is not a clean result ([b87037c](https://github.com/Easonliuuuuu/vsfleet/commit/b87037cdfd1436f1562b8c23e1699cc6299513a3))
* **topology:** keep same-named objects in one vCenter distinct ([a6f92ce](https://github.com/Easonliuuuuu/vsfleet/commit/a6f92ce676ea50e1f79e6b4ce87724a83f71cfaf))
* **topology:** preserve run context coverage metadata for blind analysis ([a72b8d9](https://github.com/Easonliuuuuu/vsfleet/commit/a72b8d9fe4d01bab82b4a83df3084d3edc4523db))
* **trends:** make context selection authoritative for scoped trends ([49ecb82](https://github.com/Easonliuuuuu/vsfleet/commit/49ecb820c833e5aba78135207d0ee1da9eb2ae98))
* **tui:** distinguish resolved child vapps from missing in legacy pass ([5aa848e](https://github.com/Easonliuuuuu/vsfleet/commit/5aa848ea4ce4a0dc9dc46a59941550fefc41fdf7))
* **tui:** give the vApp VM pane the real detail cursor and actions ([8c46832](https://github.com/Easonliuuuuu/vsfleet/commit/8c4683236f99eb52c18a7e98a5f6fc0bc2415f58))
* **tui:** hide History capture when no assessment collector is configured ([adfa251](https://github.com/Easonliuuuuu/vsfleet/commit/adfa251faa81bb3f771a5de4c1b4eec72cfffa13))
* **tui:** make SSH handoffs diagnosable and proxy-safe ([9a8580a](https://github.com/Easonliuuuuu/vsfleet/commit/9a8580a5e598a9ce172015abcbd8bbf52a5952b2))
* **tui:** remove unused datastore action helper ([ffc31cc](https://github.com/Easonliuuuuu/vsfleet/commit/ffc31cc13a0d73a6b0e25ccaa6a935b13105e098))
* **tui:** render dedicated headers for timeline and timeline-detail views ([504b892](https://github.com/Easonliuuuuu/vsfleet/commit/504b892997c33a49f1f15a7bab023740070b9d8d))
* **tui:** wrap credential overlay instructions at narrow widths ([1920cf7](https://github.com/Easonliuuuuu/vsfleet/commit/1920cf7fe0e0272c284fb0e0c3cf46cca365060a))
* **vsphere:** remove unused host mapper ([43469ce](https://github.com/Easonliuuuuu/vsfleet/commit/43469ce128ca332b6f6bc19114ebe371173142b2))
* **vsphere:** use case-insensitive path comparison ([1872499](https://github.com/Easonliuuuuu/vsfleet/commit/1872499e26b5db1e80357aad8bcabb67d2d46faa))

## [0.5.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.4.0...v0.5.0) (2026-09-05)


### Features

* **demo:** ship a credential-free demo and lead with the RVTools export ([bc77734](https://github.com/Easonliuuuuu/vsfleet/commit/bc777341669914b1fdfac064119788ec6c2825d1)), closes [#75](https://github.com/Easonliuuuuu/vsfleet/issues/75)
* **rvtools:** add the vPartition Disk Key column that joins to vDisk ([b4f9672](https://github.com/Easonliuuuuu/vsfleet/commit/b4f967233ca700088f50fe0b517601ba59c8d175))
* **rvtools:** add the vPartition tab from guest filesystem inventory ([97178f6](https://github.com/Easonliuuuuu/vsfleet/commit/97178f631d79cca68e5dbf4f5a3ef51eb3e7f36d))
* **tui:** add a comparison bar to the History Changes screen ([64e3210](https://github.com/Easonliuuuuu/vsfleet/commit/64e32100941fd484976b6390c47899d07455f253))
* **tui:** open vApp member workspace ([d0d03b9](https://github.com/Easonliuuuuu/vsfleet/commit/d0d03b9c83abac5ad41ed73d907f477100b2f746))
* **tui:** split the Changes list and its inspector side by side ([1128931](https://github.com/Easonliuuuuu/vsfleet/commit/11289319a0a3f4d393b2ad2fb76cb804a047aadd))


### Bug Fixes

* **rvtools.go:** report vDisk/vNetwork coverage from the VM collection status ([b95ceb0](https://github.com/Easonliuuuuu/vsfleet/commit/b95ceb0fa99981f73a55fc6e32a4fd2a439b70c3))
* **tui:** load large estates in pages instead of timing out at 30s ([40d9a08](https://github.com/Easonliuuuuu/vsfleet/commit/40d9a0887122e8b091620333d30512c78a8b3b44))

## [0.4.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.3.2...v0.4.0) (2026-09-04)


### Features

* **report:** add RVTools CSV export and vCPU/vMemory/vTools tabs ([0ae6c2a](https://github.com/Easonliuuuuu/vsfleet/commit/0ae6c2a2ddf7c9328876524c022a93a6ab5df084))
* **testbed:** add authenticated connected local simulator ([3153678](https://github.com/Easonliuuuuu/vsfleet/commit/3153678f36e3eb9e9167cd01314d84c3c673aeb9))


### Bug Fixes

* **assessment:** apply sqlite pragmas to every pooled connection ([01ca04e](https://github.com/Easonliuuuuu/vsfleet/commit/01ca04e51183de006dfdf990ebb2b36b6ecb2710))
* **tui:** defer interactive credentials until explicit load ([ed23bc0](https://github.com/Easonliuuuuu/vsfleet/commit/ed23bc09f711b46c3836324ae8265ef839f01895))
* **tui:** give the history hub one meaning for n and honest pane hints ([f567694](https://github.com/Easonliuuuuu/vsfleet/commit/f5676945c9ed0565086b6f1ef0fbe6c0951e85da))
* **tui:** scope history capture to the vCenter in scope and gate its prompts ([40aed9b](https://github.com/Easonliuuuuu/vsfleet/commit/40aed9bc3d76e0116bc1b05c2cfcef5630dfe6be))

## [0.3.2](https://github.com/Easonliuuuuu/vsfleet/compare/v0.3.1...v0.3.2) (2026-09-04)


### Bug Fixes

* **tui:** keep vApps and history discoverable ([ee1bda7](https://github.com/Easonliuuuuu/vsfleet/commit/ee1bda7b09608fce895cf579be29c5b4aad01d87))
* **tui:** show loading pane before startup credential prompt ([07560c3](https://github.com/Easonliuuuuu/vsfleet/commit/07560c38f81b931e101f0946d1e687562caf82d2))
* **tui:** stop unsolicited cross-context password prompts ([5c784d4](https://github.com/Easonliuuuuu/vsfleet/commit/5c784d4c3b069ca67e064697d5d57bb243838f81))

## [0.3.1](https://github.com/Easonliuuuuu/vsfleet/compare/v0.3.0...v0.3.1) (2026-09-04)


### Bug Fixes

* **release:** match Homebrew cask to the archive id ([61e42a2](https://github.com/Easonliuuuuu/vsfleet/commit/61e42a2850c345bdcbd665b87b4b7adb8b75dce0))

## [0.3.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.2.0...v0.3.0) (2026-09-04)


### Features

* **assessment:** add deterministic RVTools exports ([ba3004d](https://github.com/Easonliuuuuu/vsfleet/commit/ba3004ddf230d3aa4a9bbf438d46409c62d4387b))
* **assessment:** add estate trends and ledger maintenance ([a14a814](https://github.com/Easonliuuuuu/vsfleet/commit/a14a81431775c9d237f04aa3050c0c1921369689))
* **assessment:** add labeled VM timelines and drift policies ([11cddf6](https://github.com/Easonliuuuuu/vsfleet/commit/11cddf611a4c102581851ed6fe92bd054b27e500))
* **assessment:** add persistent VM drift history and TUI changes ([e31382c](https://github.com/Easonliuuuuu/vsfleet/commit/e31382c704b8ded2810bc9cc86d659f555b77935))
* **report:** add per-VM disk and network inventory ([5c977fe](https://github.com/Easonliuuuuu/vsfleet/commit/5c977fea3186cdb3449226293c8a1e923fd16414))
* **skills:** add show-me visual skill and enhance git-commit with visual summaries ([7b92f4b](https://github.com/Easonliuuuuu/vsfleet/commit/7b92f4b7413c86ed73eee7081bb93633d8968d27))
* **tui:** prioritize the visible kind and fetch the rest concurrently ([5fb7a24](https://github.com/Easonliuuuuu/vsfleet/commit/5fb7a247095d237dcf8448ba46c4dd98633e98b9))
* **tui:** re-read inventory in the background so the table stays current ([eb7ebe9](https://github.com/Easonliuuuuu/vsfleet/commit/eb7ebe913cb7d2e98a52a88dd69dedb294e499de))
* **tui:** tier the background refresh by what is on screen ([00953c3](https://github.com/Easonliuuuuu/vsfleet/commit/00953c35c300a47f7fbb60dbb75dcc04f5c0223f))
* **vsphere:** add read-only vApp inventory support ([7c6249c](https://github.com/Easonliuuuuu/vsfleet/commit/7c6249c4d8f593e04cc5d33aeed7caaafeb02efb))
* **vsphere:** scope inventory retrieval to the configured datacenter ([46a4f7d](https://github.com/Easonliuuuuu/vsfleet/commit/46a4f7dceaae805b51b3cffbea7fb80d72f9c6f9))


### Bug Fixes

* **assessment:** remove unused timestamp helper ([1c225fa](https://github.com/Easonliuuuuu/vsfleet/commit/1c225fae1aae856506e42ba63b6e955f71945eac))
* **cli:** close export test history on windows ([a6dba87](https://github.com/Easonliuuuuu/vsfleet/commit/a6dba87382631edd842c0102c4b6a994e66f2b00))
* **contextops.go:** fall back to a prompt credential when the keyring is unavailable ([8c228cc](https://github.com/Easonliuuuuu/vsfleet/commit/8c228ccdebaf1502bbfb003b824597f02ad57df0))
* **session:** bound inventory enumeration by --timeout, not just connecting ([5564a74](https://github.com/Easonliuuuuu/vsfleet/commit/5564a744dcf57a13a4d57cde54100860c5dc7c6e))
* **tui:** lazily authenticate context panes ([391c1e6](https://github.com/Easonliuuuuu/vsfleet/commit/391c1e6a3fb5a09eac455351752aeac8105ac24f))
* **tui:** prioritize controls in focused search inputs ([2ef2733](https://github.com/Easonliuuuuu/vsfleet/commit/2ef2733fa2f9a7baa13d949cf9f639b229f55a54))
* **tui:** require a terminal before launching the interface ([7b70fbe](https://github.com/Easonliuuuuu/vsfleet/commit/7b70fbe149485e40734b01677de8733a6dc02398))
* **tui:** resolve the selected context's credentials before Bubble Tea and stop prefetching offscreen contexts ([7d18e78](https://github.com/Easonliuuuuu/vsfleet/commit/7d18e78733c54fd8e121ef0142f66194e10ec703))
* **tui:** stop background credential prompts from racing Bubble Tea for stdin ([71eafb0](https://github.com/Easonliuuuuu/vsfleet/commit/71eafb0d1df0f5705181d4d9ed47ebe25681edc1))
* **tui:** track inventory freshness per resource kind ([bf8cd25](https://github.com/Easonliuuuuu/vsfleet/commit/bf8cd25771d081ebb2c69cd239de8b5a58944c86))
* **ui.go:** keep pflag an indirect dependency ([eeb1363](https://github.com/Easonliuuuuu/vsfleet/commit/eeb1363e3a600c2d3f62d3df05386c6bc290a7a1))

## [0.2.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.1.0...v0.2.0) (2026-09-03)


### ⚠ BREAKING CHANGES

* **tui:** TUI keybindings changed. tab now opens the estate-wide search instead of switching panes, and n/e/x moved to the contexts screen behind c. Resource kinds gained 1-7 alongside the existing h/l cycling.

### Features

* **tui:** flatten the browse screen and add estate-wide search ([42cb93b](https://github.com/Easonliuuuuu/vsfleet/commit/42cb93b0bcd5a641177dd518ab618d16ea60fa8c))


### Bug Fixes

* **model.go:** clear the load note when the scope changes ([f89f93f](https://github.com/Easonliuuuuu/vsfleet/commit/f89f93f035b0a9e1e2ac4b6798f2a2eb81001ac9))
* **session:** invalidate a context's session and cache when it is edited ([b50762e](https://github.com/Easonliuuuuu/vsfleet/commit/b50762e03c13f72941fbc1f33de4531fe09c76b7))

## [0.1.0](https://github.com/Easonliuuuuu/vsfleet/compare/v0.0.1...v0.1.0) (2026-09-02)


### ⚠ BREAKING CHANGES

* **repo:** the vctui executable, Go module path, VCTUI_CONFIG/VCTUI_STATE variables, vctui config and state directories, and vctui keyring service are replaced by their vcfleet equivalents. Existing users must migrate configuration and credentials manually.

### Features

* **cache:** add a bounded, stale-preserving inventory cache; wire into the TUI ([5a4a075](https://github.com/Easonliuuuuu/vsfleet/commit/5a4a075ffa82172901f64274c279ac88b87508fb))
* **cli:** add proxy flags, wizard prompts and show output for the new routes ([e5fa27b](https://github.com/Easonliuuuuu/vsfleet/commit/e5fa27bcc8290222f90bb9ed2c9f5a204bec791f))
* **cli:** add the command line, diagnostics and cross-vCenter search ([4437247](https://github.com/Easonliuuuuu/vsfleet/commit/443724780ad0760db4312a3f11287f8ca28eeaf8))
* **internal:** add configuration, credential, transport and vSphere layers ([9117202](https://github.com/Easonliuuuuu/vsfleet/commit/911720206d043b6fe183fe4b90e02093bb916393))
* **readme:** add reproducible terminal demo ([9565598](https://github.com/Easonliuuuuu/vsfleet/commit/9565598f7e81ad48e21cd657aa245cb3caba6ee0))
* **testbed:** add synthetic vCenter development environment ([c7e0122](https://github.com/Easonliuuuuu/vsfleet/commit/c7e0122fa812d2d874b037fcec77aa7d5e50c5e6))
* **transport:** add HTTP and HTTPS CONNECT proxy routes ([fc19d91](https://github.com/Easonliuuuuu/vsfleet/commit/fc19d91798af6587bf34d469e472e9964106bd06))
* **tui:** add the terminal interface for browsing every vCenter ([3d364bc](https://github.com/Easonliuuuuu/vsfleet/commit/3d364bc4100c6d146a35ce31f168a24e22044e0a))
* **tui:** draw the row status glyph in its own gutter ([d788387](https://github.com/Easonliuuuuu/vsfleet/commit/d78838753c302991d493373f2b0cea3e0a7cc366))
* **tui:** launch the interface by default and manage contexts from it ([af00847](https://github.com/Easonliuuuuu/vsfleet/commit/af00847ee795df7fde4d76487959dc959520e8b2))
* **tui:** remember the last context, tab and sort mode between runs ([b6afa64](https://github.com/Easonliuuuuu/vsfleet/commit/b6afa649c202b11862df0528254ffa2ddce12c75))
* **tui:** support http/https proxy routes in the context form ([d56d6b8](https://github.com/Easonliuuuuu/vsfleet/commit/d56d6b892ee768d7c56bad23523af22da9f913cc))
* **vsphere:** return a partial inventory when one resource kind fails to list ([06f6f4c](https://github.com/Easonliuuuuu/vsfleet/commit/06f6f4cf766ef4012c399aac6ae1d01b66ab3807))


### Bug Fixes

* **cli_test.go:** bound the bare-command TTY test with a context deadline ([dfba606](https://github.com/Easonliuuuuu/vsfleet/commit/dfba60649640ca523072d07f0bb62191dfa709aa))
* **cli_test.go:** stop launching a real terminal program in CI ([d51cb47](https://github.com/Easonliuuuuu/vsfleet/commit/d51cb4754e040f2cde40ea81777aad4102aadea4))
* **release:** keep initial release in pre-major range ([51c01cc](https://github.com/Easonliuuuuu/vsfleet/commit/51c01cc8aefff92b30c9bc2ee19c6a962ca17d00))
* **tui:** widen the power column and drop the redundant scope marker ([c0373a4](https://github.com/Easonliuuuuu/vsfleet/commit/c0373a47adaa4ba9f5f5a4fe9db1bb67c328b2f5))
* **types.go:** pluralise the inventory count summary ([2e79c2c](https://github.com/Easonliuuuuu/vsfleet/commit/2e79c2c4a58d75348d9001b2b784b06d19112c33))
* **vsphere:** distinguish a rejected proxy password from a dead connection ([8cd540e](https://github.com/Easonliuuuuu/vsfleet/commit/8cd540e05de39e38cf0df40bd78cd095fe6255db))
* **vsphere:** name the context in interactive password prompts ([0d73d8e](https://github.com/Easonliuuuuu/vsfleet/commit/0d73d8eb83d947c9d7c43cf12a995b25a38fb320))
* **vsphere:** resolve a proxy credential once per diagnosis, not once per dialer ([319cb03](https://github.com/Easonliuuuuu/vsfleet/commit/319cb03c5e3b5a4ba7292a93586066a9a4a01b53))


### Miscellaneous Chores

* **repo:** rename project to vcfleet ([eadc588](https://github.com/Easonliuuuuu/vsfleet/commit/eadc588b2d7a15b24df803bd9ff0b7bd1c2f5f16))
